package reader

import (
	"regexp"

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
	schemaRef     = regexp.MustCompile(`^#/components/schemas/(` + declarationNameGrammar + `)$`)
	propertyName  = regexp.MustCompile(`^[a-z][A-Za-z0-9_]*$`)
	enumValue     = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_-]*$`)
)

// keys some kind accepts, so one on the wrong kind reads "not allowed on", not "not part of the dialect"
var dialectKeys = map[string]bool{
	"format": true, "minLength": true, "maxLength": true, "pattern": true,
	"minimum": true, "maximum": true, "exclusiveMinimum": true, "exclusiveMaximum": true,
	"items": true, "minItems": true, "maxItems": true,
	"properties": true, "required": true, "additionalProperties": true,
	"enum": true, "const": true, "discriminator": true,
}

var compositeMessages = map[string]string{
	"anyOf": "anyOf is not supported; use oneOf with a discriminator",
	"allOf": "allOf is not supported; write the properties out in one object",
	"not":   `"not" is not supported`,
	"if":    `"if" is not supported`,
	"then":  `"then" is not supported`,
	"else":  `"else" is not supported`,
}

type entry struct{ key, value *yaml.Node }

type schemaResult struct {
	schemaType model.Type
	doc        string
	nullable   bool
}

var invalidResult = schemaResult{schemaType: model.Invalid{}}

func positionOf(node *yaml.Node) model.Pos {
	return model.Pos{Line: node.Line, Col: node.Column}
}

// nullable when written in a nullable form; any diagnostic makes the type model.Invalid
func (r *reader) readSchema(node *yaml.Node, where position) schemaResult {
	if node.Kind != yaml.MappingNode {
		r.add(node, "schema must be a mapping")
		return invalidResult
	}

	before := len(*r.diagnostics)
	entries := r.schemaEntries(node)
	result := r.readKind(node, entries, where)
	if len(*r.diagnostics) > before {
		result.schemaType = model.Invalid{}
	}
	return result
}

func (r *reader) schemaEntries(node *yaml.Node) []entry {
	r.checkDuplicateKeys(node)
	var entries []entry
	for key, value := range firstOfEachKey(node) {
		entries = append(entries, entry{key: key, value: value})
	}
	return entries
}

func (r *reader) readKind(node *yaml.Node, entries []entry, where position) schemaResult {
	if r.refuseComposites(entries) {
		return invalidResult
	}
	if refEntry, ok := lookup(entries, "$ref"); ok {
		return r.readRef(entries, refEntry, where)
	}
	if oneOfEntry, ok := lookup(entries, "oneOf"); ok {
		return r.readOneOf(node, entries, oneOfEntry, where)
	}

	typeEntry, ok := lookup(entries, "type")
	if !ok {
		r.add(node, `schema has no "type"; every schema must state one`)
		return invalidResult
	}
	typeNode, nullable, ok := r.readTypeNode(typeEntry.value, where)
	if !ok {
		return invalidResult
	}

	var schemaType model.Type
	var doc string
	switch typeName := typeNode.Value; typeName {
	case "string":
		schemaType, doc = r.readString(node, entries, typeNode, where)
	case "boolean", "integer", "number":
		schemaType, doc = r.readPrimitive(node, entries, typeName, typeNode)
	case "array":
		schemaType, doc = r.readArray(node, entries, typeNode)
	case "object":
		schemaType, doc = r.readObjectOrMap(entries, typeNode, where)
	case "null":
		r.add(typeNode, `type "null" is not supported on its own; write [T, "null"] on an object field`)
		return invalidResult
	default:
		r.add(typeNode, "type %q is not part of the TanGo dialect", typeName)
		return invalidResult
	}
	return schemaResult{schemaType: schemaType, doc: doc, nullable: nullable}
}

// true when any schema-combining keyword was found
func (r *reader) refuseComposites(entries []entry) bool {
	found := false
	for _, current := range entries {
		if message, refused := compositeMessages[current.key.Value]; refused {
			r.add(current.key, "%s", message)
			found = true
		}
	}
	return found
}

// [T, "null"] gives T's node and nullable true, which only an object field may use
func (r *reader) readTypeNode(value *yaml.Node, where position) (typeNode *yaml.Node, nullable, ok bool) {
	switch value.Kind {
	case yaml.ScalarNode:
		return value, false, true
	case yaml.SequenceNode:
		typeNode = nullableTypeName(value)
		if typeNode == nil {
			r.add(value, `type list must be exactly [T, "null"]`)
			return nil, false, false
		}
		if where != field {
			r.add(value, "null is only allowed on an object field")
			return nil, false, false
		}
		return typeNode, true, true
	}
	r.add(value, "%q is not part of the TanGo dialect", "type")
	return nil, false, false
}

// T from a two-entry list of T and "null" in either order, else nil
func nullableTypeName(list *yaml.Node) *yaml.Node {
	if len(list.Content) != 2 {
		return nil
	}
	first, second := list.Content[0], list.Content[1]
	if first.Kind != yaml.ScalarNode || second.Kind != yaml.ScalarNode {
		return nil
	}
	switch {
	case second.Value == "null" && first.Value != "null":
		return first
	case first.Value == "null" && second.Value != "null":
		return second
	}
	return nil
}

// key next to a keyword that allows no others
func (r *reader) refuseBeside(key *yaml.Node, keyword string) {
	if key.Value == "nullable" {
		r.refuseKey(key, "")
		return
	}
	r.add(key, "%q is not allowed beside %s", key.Value, keyword)
}

func lookup(entries []entry, name string) (entry, bool) {
	for _, candidate := range entries {
		if candidate.key.Value == name {
			return candidate, true
		}
	}
	return entry{}, false
}
