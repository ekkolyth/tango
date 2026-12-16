package reader

import (
	"strconv"

	"go.yaml.in/yaml/v4"

	"github.com/ekkolyth/tango/internal/model"
)

var allowedKeys = map[string]map[string]bool{
	"string":  {"type": true, "description": true, "format": true, "minLength": true, "maxLength": true, "pattern": true},
	"boolean": {"type": true, "description": true},
	"integer": {"type": true, "description": true, "format": true, "minimum": true, "maximum": true, "exclusiveMinimum": true, "exclusiveMaximum": true},
	"number":  {"type": true, "description": true, "format": true, "minimum": true, "maximum": true, "exclusiveMinimum": true, "exclusiveMaximum": true},
}

var formatKinds = map[string]map[string]model.PrimitiveKind{
	"string":  {"date-time": model.DateTime, "date": model.Date, "uuid": model.UUID},
	"integer": {"int32": model.Int32, "int64": model.Int64},
	"number":  {"double": model.Float64},
}

var formatAdvice = map[string]string{
	"string":  "use date-time, date, or uuid, or no format",
	"integer": "use int32 or int64",
	"number":  "use double",
}

func (r *reader) readPrimitive(node *yaml.Node, entries []entry, typeName string, typeNode *yaml.Node) (model.Type, string) {
	primitive := model.Primitive{
		Kind: r.primitiveKind(typeName, typeNode, entries),
		Pos:  positionOf(node),
	}
	_, hasFormat := lookup(entries, "format")

	var doc string
	for _, current := range entries {
		name := current.key.Value
		switch {
		case name == "type":
		case !allowedKeys[typeName][name]:
			r.refuseKey(current.key, typeName)
		case name == "description":
			doc = r.readDescription(current)
		case name == "format":
		case typeName == "string" && hasFormat:
			r.add(current.key, "%q only applies to a string with no format", name)
		case name == "minLength":
			primitive.MinLength = r.readCount(current)
		case name == "maxLength":
			primitive.MaxLength = r.readCount(current)
		case name == "pattern":
			primitive.Pattern, primitive.PatternPos = r.readPattern(current)
		case name == "minimum":
			primitive.Minimum = r.readNumber(current)
		case name == "maximum":
			primitive.Maximum = r.readNumber(current)
		case name == "exclusiveMinimum":
			primitive.ExclusiveMinimum = r.readNumber(current)
		case name == "exclusiveMaximum":
			primitive.ExclusiveMaximum = r.readNumber(current)
		}
	}
	return primitive, doc
}

// after a refusal the kind is meaningless: the schema becomes model.Invalid
func (r *reader) primitiveKind(typeName string, typeNode *yaml.Node, entries []entry) model.PrimitiveKind {
	if typeName == "boolean" {
		return model.Boolean
	}

	format, hasFormat := lookup(entries, "format")
	if !hasFormat {
		switch typeName {
		case "integer":
			r.add(typeNode, `integer needs "format: int32" or "format: int64"`)
		case "number":
			r.add(typeNode, `number needs "format: double"`)
		}
		return model.String
	}

	if format.value.Kind != yaml.ScalarNode {
		r.add(format.value, `"format" must be a string`)
		return model.String
	}

	kind, supported := formatKinds[typeName][format.value.Value]
	if !supported {
		r.add(format.value, "%s format %q is not supported; %s", typeName, format.value.Value, formatAdvice[typeName])
	}
	return kind
}

func article(typeName string) string {
	switch typeName {
	case "integer", "array", "object":
		return "an"
	}
	return "a"
}

func (r *reader) refuseKey(key *yaml.Node, typeName string) {
	if key.Value == "nullable" {
		r.add(key, `nullable is OpenAPI 3.0; write type: [T, "null"] on an object field`)
		return
	}
	if dialectKeys[key.Value] {
		r.add(key, "%q is not allowed on %s %s", key.Value, article(typeName), typeName)
		return
	}
	r.add(key, "%q is not part of the TanGo dialect", key.Value)
}

func (r *reader) readDescription(current entry) string {
	if current.value.Kind != yaml.ScalarNode || current.value.Tag != "!!str" {
		r.add(current.value, `"description" must be a string`)
		return ""
	}
	return current.value.Value
}

func isQuoted(node *yaml.Node) bool {
	return node.Style&(yaml.DoubleQuotedStyle|yaml.SingleQuotedStyle) != 0
}

func (r *reader) readCount(current entry) *int {
	node := current.value
	if node.Kind == yaml.ScalarNode && node.Tag == "!!int" && !isQuoted(node) && countLiteral.MatchString(node.Value) {
		if count, err := strconv.Atoi(node.Value); err == nil {
			return &count
		}
	}
	r.add(node, "%q must be a non-negative integer", current.key.Value)
	return nil
}

func (r *reader) readNumber(current entry) *model.Number {
	node := current.value
	isNumeric := node.Tag == "!!int" || node.Tag == "!!float"
	if node.Kind != yaml.ScalarNode || !isNumeric || isQuoted(node) || !numberLiteral.MatchString(node.Value) {
		r.add(node, "%q must be a number", current.key.Value)
		return nil
	}
	number := model.Number(node.Value)
	return &number
}

func (r *reader) readPattern(current entry) (*string, model.Pos) {
	node := current.value
	if node.Kind != yaml.ScalarNode || node.Tag != "!!str" {
		r.add(node, `"pattern" must be a string`)
		return nil, model.Pos{}
	}
	return &node.Value, positionOf(node)
}
