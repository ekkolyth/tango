package reader

import (
	"go.yaml.in/yaml/v4"

	"github.com/ekkolyth/tango/internal/model"
)

// name from "#/components/schemas/<Name>"
func (r *reader) parseRef(value *yaml.Node) (string, bool) {
	if value.Kind == yaml.ScalarNode {
		if match := schemaRef.FindStringSubmatch(value.Value); match != nil {
			return match[1], true
		}
	}
	r.add(value, `$ref must be "#/components/schemas/<Name>"; other files and paths are not supported`)
	return "", false
}

func (r *reader) readRef(entries []entry, refEntry entry, where position) schemaResult {
	var doc string
	for _, current := range entries {
		switch current.key.Value {
		case "$ref":
		case "description":
			doc = r.readDescription(current)
		default:
			r.refuseBeside(current.key, "$ref")
		}
	}

	name, ok := r.parseRef(refEntry.value)
	if !ok {
		return schemaResult{schemaType: model.Invalid{}, doc: doc}
	}
	if where == declaration {
		r.add(refEntry.key, "a schema cannot be only a $ref; reference %q directly where it is used", name)
	}
	return schemaResult{schemaType: model.Ref{Name: name, Pos: positionOf(refEntry.value)}, doc: doc}
}
