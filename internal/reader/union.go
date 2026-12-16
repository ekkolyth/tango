package reader

import (
	"go.yaml.in/yaml/v4"

	"github.com/ekkolyth/tango/internal/model"
)

func (r *reader) readOneOf(node *yaml.Node, entries []entry, oneOfEntry entry, where position) schemaResult {
	var doc string
	for _, current := range entries {
		switch current.key.Value {
		case "oneOf", "discriminator":
		case "description":
			doc = r.readDescription(current)
		default:
			r.refuseBeside(current.key, "oneOf")
		}
	}

	list := oneOfEntry.value
	if list.Kind != yaml.SequenceNode {
		r.add(list, "oneOf must be a list of schemas")
		return schemaResult{schemaType: model.Invalid{}, doc: doc}
	}

	_, hasDiscriminator := lookup(entries, "discriminator")
	if refNode := nullableRefNode(list); refNode != nil && !hasDiscriminator {
		return r.readNullableRef(oneOfEntry, refNode, doc, where)
	}
	if where != declaration {
		r.add(oneOfEntry.key, "inline union is not supported; declare it under components/schemas and use $ref")
		return schemaResult{schemaType: model.Invalid{}, doc: doc}
	}
	if len(list.Content) < 2 {
		r.add(list, "oneOf needs at least two entries")
		return schemaResult{schemaType: model.Invalid{}, doc: doc}
	}

	union := model.Union{Pos: positionOf(node)}
	r.readDiscriminator(entries, oneOfEntry, &union)
	for _, item := range list.Content {
		refNode := loneRef(item)
		if refNode == nil {
			r.add(item, "oneOf entries must each be a $ref")
			continue
		}
		if name, ok := r.parseRef(refNode); ok {
			union.Variants = append(union.Variants, model.Ref{Name: name, Pos: positionOf(refNode)})
		}
	}
	return schemaResult{schemaType: union, doc: doc}
}

func (r *reader) readNullableRef(oneOfEntry entry, refNode *yaml.Node, doc string, where position) schemaResult {
	if where != field {
		r.add(oneOfEntry.key, "null is only allowed on an object field")
		return schemaResult{schemaType: model.Invalid{}, doc: doc}
	}
	name, ok := r.parseRef(refNode)
	if !ok {
		return schemaResult{schemaType: model.Invalid{}, doc: doc}
	}
	return schemaResult{
		schemaType: model.Ref{Name: name, Pos: positionOf(refNode)},
		doc:        doc,
		nullable:   true,
	}
}

// value of a mapping whose only key is $ref
func loneRef(node *yaml.Node) *yaml.Node {
	if node.Kind != yaml.MappingNode || len(node.Content) != 2 || node.Content[0].Value != "$ref" {
		return nil
	}
	return node.Content[1]
}

func isNullSchema(node *yaml.Node) bool {
	if node.Kind != yaml.MappingNode || len(node.Content) != 2 || node.Content[0].Value != "type" {
		return false
	}
	return node.Content[1].Kind == yaml.ScalarNode && node.Content[1].Value == "null"
}

// $ref value of exactly one lone $ref and {type: "null"}, either order
func nullableRefNode(list *yaml.Node) *yaml.Node {
	if len(list.Content) != 2 {
		return nil
	}
	first, second := list.Content[0], list.Content[1]
	switch {
	case isNullSchema(second):
		return loneRef(first)
	case isNullSchema(first):
		return loneRef(second)
	}
	return nil
}

func (r *reader) readDiscriminator(entries []entry, oneOfEntry entry, union *model.Union) {
	const missing = "oneOf needs a discriminator with a propertyName"
	discriminator, ok := lookup(entries, "discriminator")
	if !ok {
		r.add(oneOfEntry.key, missing)
		return
	}
	if discriminator.value.Kind != yaml.MappingNode {
		r.add(discriminator.value, missing)
		return
	}

	for _, current := range r.schemaEntries(discriminator.value) {
		switch current.key.Value {
		case "propertyName":
			if current.value.Kind == yaml.ScalarNode && current.value.Value != "" {
				union.Discriminator = current.value.Value
			}
		case "mapping":
			union.Mapping = r.readMapping(current.value)
		default:
			r.add(current.key, "%q is not part of the TanGo dialect", current.key.Value)
		}
	}
	if union.Discriminator == "" {
		r.add(discriminator.value, missing)
	}
}

func (r *reader) readMapping(node *yaml.Node) map[string]string {
	if node.Kind != yaml.MappingNode {
		r.add(node, `"mapping" must be a mapping`)
		return nil
	}
	mapping := map[string]string{}
	for _, current := range r.schemaEntries(node) {
		if name, ok := r.parseRef(current.value); ok {
			mapping[current.key.Value] = name
		}
	}
	return mapping
}
