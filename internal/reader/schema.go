package reader

import (
	"regexp"
	"slices"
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
	schemaRef     = regexp.MustCompile(`^#/components/schemas/([A-Z][A-Za-z0-9]*)$`)
	propertyName  = regexp.MustCompile(`^[a-z][A-Za-z0-9_]*$`)
	enumValue     = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_-]*$`)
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

// arrayKeys, objectKeys and mapKeys are the keys each composite type accepts.
var (
	arrayKeys  = map[string]bool{"type": true, "description": true, "items": true, "minItems": true, "maxItems": true}
	objectKeys = map[string]bool{"type": true, "description": true, "properties": true, "required": true}
	mapKeys    = map[string]bool{"type": true, "description": true, "additionalProperties": true}
)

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

type schemaResult struct {
	schemaType model.Type
	doc        string
	nullable   bool
}

var invalidResult = schemaResult{schemaType: model.Invalid{}}

func positionOf(node *yaml.Node) model.Pos {
	return model.Pos{Line: node.Line, Col: node.Column}
}

// readSchema returns the schema's type, description, and whether it was
// written in a nullable form. A schema that produced any diagnostic comes
// back as model.Invalid.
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

// refuseComposites reports every keyword that combines schemas in a way the
// dialect leaves out, and says whether it found any.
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

// readTypeNode returns the scalar naming the type. For the [T, "null"] list
// form it returns T's node and nullable true, which only an object field may use.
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

// nullableTypeName returns T from a two-entry list holding T and "null" in
// either order, or nil for any other list.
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

// spelling shows a scalar the way the spec wrote it: strings quoted, other
// scalars bare.
func spelling(node *yaml.Node) string {
	switch {
	case node.Kind != yaml.ScalarNode:
		return "<nested>"
	case node.Tag == "!!str":
		return strconv.Quote(node.Value)
	}
	return node.Value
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
	if requiredEntry, ok := lookup(entries, "required"); ok {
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

// parseRef returns the declaration name a "#/components/schemas/<Name>"
// reference points at.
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

// loneRef returns the $ref value of a mapping whose only key is $ref.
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

// nullableRefNode returns the $ref value when list is exactly one lone $ref
// and {type: "null"}, in either order.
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

// refuseBeside reports a key sitting next to a keyword that allows no others.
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
	if key.Value == "nullable" {
		r.add(key, `nullable is OpenAPI 3.0; write type: [T, "null"] on an object field`)
		return
	}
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
