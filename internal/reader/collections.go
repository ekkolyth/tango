package reader

import (
	"slices"

	"go.yaml.in/yaml/v4"

	"github.com/ekkolyth/tango/internal/model"
)

var (
	arrayKeys  = map[string]bool{"type": true, "description": true, "items": true, "minItems": true, "maxItems": true}
	objectKeys = map[string]bool{"type": true, "description": true, "properties": true, "required": true}
	mapKeys    = map[string]bool{"type": true, "description": true, "additionalProperties": true}
)

func (r *reader) readArray(node *yaml.Node, entries []entry, typeNode *yaml.Node) (model.Type, string) {
	array := model.Array{Elem: model.Invalid{}, Pos: positionOf(node)}
	if _, hasItems := lookup(entries, "items"); !hasItems {
		r.add(typeNode, `array needs "items"`)
	}

	var doc string
	for _, current := range entries {
		switch name := current.key.Value; {
		case !arrayKeys[name]:
			r.refuseKey(current.key, "array")
		case name == "description":
			doc = r.readDescription(current)
		case name == "items":
			array.Elem = r.readSchema(current.value, element).schemaType
		case name == "minItems":
			array.MinItems = r.readCount(current)
		case name == "maxItems":
			array.MaxItems = r.readCount(current)
		}
	}
	return array, doc
}

func (r *reader) readObjectOrMap(entries []entry, typeNode *yaml.Node, where position) (model.Type, string) {
	propertiesEntry, hasProperties := lookup(entries, "properties")
	additionalEntry, hasAdditional := lookup(entries, "additionalProperties")

	switch {
	case hasProperties && hasAdditional:
		r.add(additionalEntry.key, "additionalProperties is not supported on an object with properties")
		return model.Invalid{}, ""
	case !hasProperties && !hasAdditional:
		r.add(typeNode, `object needs "properties" or "additionalProperties"`)
		return model.Invalid{}, ""
	case hasAdditional:
		return r.readMap(entries, additionalEntry)
	case where != declaration:
		r.add(typeNode, "inline object is not supported; declare it under components/schemas and use $ref")
		return model.Invalid{}, ""
	}
	return r.readObject(entries, propertiesEntry)
}

func (r *reader) readMap(entries []entry, additionalEntry entry) (model.Type, string) {
	var doc string
	for _, current := range entries {
		if !mapKeys[current.key.Value] {
			r.refuseKey(current.key, "object")
			continue
		}
		if current.key.Value == "description" {
			doc = r.readDescription(current)
		}
	}

	value := additionalEntry.value
	if value.Kind != yaml.MappingNode {
		r.add(value, "additionalProperties must be a schema")
		return model.Invalid{}, doc
	}
	return model.Map{Value: r.readSchema(value, element).schemaType}, doc
}

func (r *reader) readObject(entries []entry, propertiesEntry entry) (model.Type, string) {
	var doc string
	for _, current := range entries {
		switch name := current.key.Value; {
		case !objectKeys[name]:
			r.refuseKey(current.key, "object")
		case name == "description":
			doc = r.readDescription(current)
		}
	}

	fields := r.readFields(propertiesEntry.value)
	if requiredEntry, ok := lookup(entries, "required"); ok && propertiesEntry.value.Kind == yaml.MappingNode {
		r.markRequired(requiredEntry.value, fields)
	}
	return model.Object{Fields: fields}, doc
}

func (r *reader) readFields(properties *yaml.Node) []model.Field {
	if properties.Kind != yaml.MappingNode {
		r.add(properties, `"properties" must be a mapping`)
		return nil
	}

	var fields []model.Field
	for _, property := range r.schemaEntries(properties) {
		name := property.key.Value
		if !propertyName.MatchString(name) {
			r.add(property.key, "property name %q must start with a lowercase letter and use only letters, digits, and underscores", name)
		}
		result := r.readSchema(property.value, field)
		fields = append(fields, model.Field{
			Name:     name,
			Doc:      result.doc,
			Type:     result.schemaType,
			Nullable: result.nullable,
			Pos:      positionOf(property.key),
		})
	}
	return fields
}

func (r *reader) markRequired(list *yaml.Node, fields []model.Field) {
	if list.Kind != yaml.SequenceNode {
		r.add(list, `"required" must be a list of property names`)
		return
	}

	listed := map[string]bool{}
	for _, item := range list.Content {
		if item.Kind != yaml.ScalarNode {
			r.add(item, `"required" must be a list of property names`)
			continue
		}
		name := item.Value
		if listed[name] {
			r.add(item, "required lists %q twice", name)
			continue
		}
		listed[name] = true

		index := slices.IndexFunc(fields, func(candidate model.Field) bool { return candidate.Name == name })
		if index < 0 {
			r.add(item, "required property %q is not declared in properties", name)
			continue
		}
		fields[index].Required = true
	}
}
