package reader

import (
	"strconv"

	"go.yaml.in/yaml/v4"

	"github.com/ekkolyth/tango/internal/model"
)

func (r *reader) readString(node *yaml.Node, entries []entry, typeNode *yaml.Node, where position) (model.Type, string) {
	if enumEntry, ok := lookup(entries, "enum"); ok {
		return r.readEnum(entries, enumEntry, where)
	}
	if constEntry, ok := lookup(entries, "const"); ok {
		return r.readLiteral(entries, constEntry, where)
	}
	return r.readPrimitive(node, entries, "string", typeNode)
}

func (r *reader) readEnum(entries []entry, enumEntry entry, where position) (model.Type, string) {
	if where != declaration {
		r.add(enumEntry.key, "inline enum is not supported; declare it under components/schemas and use $ref")
		return model.Invalid{}, ""
	}

	var doc string
	for _, current := range entries {
		switch current.key.Value {
		case "type", "enum":
		case "description":
			doc = r.readDescription(current)
		default:
			r.refuseBeside(current.key, "enum")
		}
	}
	return model.Enum{Values: r.readEnumValues(enumEntry.value)}, doc
}

func (r *reader) readEnumValues(list *yaml.Node) []string {
	if list.Kind != yaml.SequenceNode {
		r.add(list, `"enum" must be a list`)
		return nil
	}
	if len(list.Content) == 0 {
		r.add(list, "enum needs at least one value")
		return nil
	}

	var values []string
	listed := map[string]bool{}
	for _, item := range list.Content {
		if item.Kind != yaml.ScalarNode || item.Tag != "!!str" || !enumValue.MatchString(item.Value) {
			r.add(item, "enum value %s must be a string of letters, digits, hyphens, and underscores, starting with a letter", spelling(item))
			continue
		}
		if listed[item.Value] {
			r.add(item, "enum lists %q twice", item.Value)
			continue
		}
		listed[item.Value] = true
		values = append(values, item.Value)
	}
	return values
}

// strings quoted, other scalars bare, as the spec wrote them
func spelling(node *yaml.Node) string {
	switch {
	case node.Kind != yaml.ScalarNode:
		return "<nested>"
	case node.Tag == "!!str":
		return strconv.Quote(node.Value)
	}
	return echo(node.Value)
}

func (r *reader) readLiteral(entries []entry, constEntry entry, where position) (model.Type, string) {
	if where != field {
		r.add(constEntry.key, "const is only supported on an object field")
		return model.Invalid{}, ""
	}

	var doc string
	for _, current := range entries {
		switch current.key.Value {
		case "type", "const":
		case "description":
			doc = r.readDescription(current)
		default:
			r.refuseBeside(current.key, "const")
		}
	}
	value := constEntry.value
	if value.Kind != yaml.ScalarNode || value.Tag != "!!str" {
		r.add(value, `"const" must be a string`)
		return model.Invalid{}, doc
	}
	return model.Literal{Value: value.Value}, doc
}
