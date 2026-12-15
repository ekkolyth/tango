package reader

import (
	"regexp"
	"strconv"

	"go.yaml.in/yaml/v4"

	"github.com/ekkolyth/tango/internal/model"
)

type position int

const (
	declaration position = iota
	field
	element
)

var (
	numberLiteral = regexp.MustCompile(`^-?(0|[1-9]\d*)(\.\d+)?([eE][+-]?\d+)?$`)
	countLiteral  = regexp.MustCompile(`^(0|[1-9]\d*)$`)
)

// allowedKeys lists, per primitive type, the keys the reader accepts.
var allowedKeys = map[string]map[string]bool{
	"string":  {"type": true, "description": true, "format": true, "minLength": true, "maxLength": true, "pattern": true},
	"boolean": {"type": true, "description": true},
	"integer": {"type": true, "description": true, "format": true, "minimum": true, "maximum": true, "exclusiveMinimum": true, "exclusiveMaximum": true},
	"number":  {"type": true, "description": true, "format": true, "minimum": true, "maximum": true, "exclusiveMinimum": true, "exclusiveMaximum": true},
}

// dialectKeys are the keys some kind accepts, so that finding one on the wrong
// kind reads "not allowed on" rather than "not part of the dialect".
var dialectKeys = map[string]bool{
	"format": true, "minLength": true, "maxLength": true, "pattern": true,
	"minimum": true, "maximum": true, "exclusiveMinimum": true, "exclusiveMaximum": true,
	"items": true, "minItems": true, "maxItems": true,
	"properties": true, "required": true, "additionalProperties": true,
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

type entry struct{ key, value *yaml.Node }

// readSchema returns the schema's type and its description. A schema that
// produced any diagnostic comes back as model.Invalid.
func (r *reader) readSchema(node *yaml.Node, where position) (model.Type, string) {
	if node.Kind != yaml.MappingNode {
		r.add(node, "schema must be a mapping")
		return model.Invalid{}, ""
	}

	before := len(*r.diagnostics)
	entries := r.schemaEntries(node)
	schemaType, doc := r.readKind(node, entries, where)
	if len(*r.diagnostics) > before {
		return model.Invalid{}, doc
	}
	return schemaType, doc
}

// schemaEntries returns the mapping's pairs in order, leaving out repeats of a
// key that checkDuplicateKeys has already reported.
func (r *reader) schemaEntries(node *yaml.Node) []entry {
	r.checkDuplicateKeys(node)
	var entries []entry
	seen := map[string]bool{}
	for i := 0; i+1 < len(node.Content); i += 2 {
		key := node.Content[i]
		if seen[key.Value] {
			continue
		}
		seen[key.Value] = true
		entries = append(entries, entry{key: key, value: node.Content[i+1]})
	}
	return entries
}

func (r *reader) readKind(node *yaml.Node, entries []entry, where position) (model.Type, string) {
	for _, keyword := range []string{"$ref", "oneOf"} {
		if found, ok := lookup(entries, keyword); ok {
			r.add(found.key, "%q is not part of the TanGo dialect", keyword)
			return model.Invalid{}, ""
		}
	}

	typeEntry, ok := lookup(entries, "type")
	if !ok {
		r.add(node, `schema has no "type"; every schema must state one`)
		return model.Invalid{}, ""
	}
	if typeEntry.value.Kind != yaml.ScalarNode {
		r.add(typeEntry.value, "%q is not part of the TanGo dialect", "type")
		return model.Invalid{}, ""
	}

	switch typeName := typeEntry.value.Value; typeName {
	case "string", "boolean", "integer", "number":
		return r.readPrimitive(node, entries, typeName, typeEntry.value)
	case "null":
		r.add(typeEntry.value, `type "null" is not supported on its own; write [T, "null"] on an object field`)
	default:
		r.add(typeEntry.value, "type %q is not part of the TanGo dialect", typeName)
	}
	return model.Invalid{}, ""
}

func lookup(entries []entry, name string) (entry, bool) {
	for _, candidate := range entries {
		if candidate.key.Value == name {
			return candidate, true
		}
	}
	return entry{}, false
}

func (r *reader) readPrimitive(node *yaml.Node, entries []entry, typeName string, typeNode *yaml.Node) (model.Type, string) {
	primitive := model.Primitive{
		Kind: r.primitiveKind(typeName, typeNode, entries),
		Pos:  model.Pos{Line: node.Line, Col: node.Column},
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

// primitiveKind reports a missing or unsupported format at the node it is
// about. After a refusal the returned kind is meaningless: the schema becomes
// model.Invalid.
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

	kind, supported := formatKinds[typeName][format.value.Value]
	if !supported {
		r.add(format.value, "%s format %q is not supported; %s", typeName, format.value.Value, formatAdvice[typeName])
	}
	return kind
}

func (r *reader) refuseKey(key *yaml.Node, typeName string) {
	if dialectKeys[key.Value] {
		r.add(key, "%q is not allowed on a %s", key.Value, typeName)
		return
	}
	r.add(key, "%q is not part of the TanGo dialect", key.Value)
}

func (r *reader) readDescription(current entry) string {
	if current.value.Kind != yaml.ScalarNode {
		r.add(current.value, `"description" must be a string`)
		return ""
	}
	return current.value.Value
}

func (r *reader) readCount(current entry) *int {
	node := current.value
	if node.Kind == yaml.ScalarNode && node.Tag == "!!int" && countLiteral.MatchString(node.Value) {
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
	if node.Kind != yaml.ScalarNode || !isNumeric || !numberLiteral.MatchString(node.Value) {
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
	return &node.Value, model.Pos{Line: node.Line, Col: node.Column}
}
