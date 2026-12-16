package goemit

import (
	"bytes"
	"fmt"
	"strconv"
	"strings"

	"github.com/ekkolyth/tango/internal/model"
	"github.com/ekkolyth/tango/internal/naming"
	"github.com/ekkolyth/tango/internal/wire"
)

// copied into each generated file so the runtime package's public surface stays small
type helper struct {
	name    string
	needs   []string
	imports []string
	source  string
}

// in the order they appear in the generated file
var helpers = []helper{
	{
		name:    "tangoObject",
		imports: []string{"bytes", "encoding/json", "errors"},
		source: `func tangoObject(data []byte) (map[string]json.RawMessage, error) {
	trimmed := bytes.TrimSpace(data)
	if len(trimmed) == 0 || trimmed[0] != '{' {
		return nil, errors.New("expected an object")
	}
	// unmarshalling into a map keeps the last of a repeated key
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(trimmed, &fields); err != nil {
		return nil, err
	}
	return fields, nil
}`,
	},
	{
		name:    "tangoArray",
		imports: []string{"bytes", "encoding/json", "errors"},
		source: `func tangoArray(data []byte) ([]json.RawMessage, error) {
	trimmed := bytes.TrimSpace(data)
	if len(trimmed) == 0 || trimmed[0] != '[' {
		return nil, errors.New("expected an array")
	}
	var items []json.RawMessage
	if err := json.Unmarshal(trimmed, &items); err != nil {
		return nil, err
	}
	return items, nil
}`,
	},
	{
		name: "tangoDepth",
		source: `// a scalar is 0, an object or array is 1 plus its deepest member, an empty one is 1
// scans the bytes once, skipping strings, and builds nothing
func tangoDepth(data []byte) int {
	depth, deepest := 0, 0
	inString, escaped := false, false
	for _, char := range data {
		switch {
		case escaped:
			escaped = false
		case inString:
			escaped = char == '\\'
			inString = char != '"'
		case char == '"':
			inString = true
		case char == '{' || char == '[':
			depth++
			deepest = max(deepest, depth)
		case char == '}' || char == ']':
			depth--
		}
	}
	return deepest
}`,
	},
	{
		name:    "tangoIsNull",
		imports: []string{"bytes", "encoding/json"},
		source: `func tangoIsNull(raw json.RawMessage) bool {
	return bytes.Equal(bytes.TrimSpace(raw), []byte("null"))
}`,
	},
	{
		name:    "tangoString",
		imports: []string{"bytes", "encoding/json", "errors"},
		source: `func tangoString(raw json.RawMessage) (string, error) {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 || trimmed[0] != '"' {
		return "", errors.New("expected a string")
	}
	var text string
	if err := json.Unmarshal(trimmed, &text); err != nil {
		return "", err
	}
	return text, nil
}`,
	},
	{
		name:    "tangoBool",
		imports: []string{"bytes", "encoding/json", "errors"},
		source: `func tangoBool(raw json.RawMessage) (bool, error) {
	switch string(bytes.TrimSpace(raw)) {
	case "true":
		return true, nil
	case "false":
		return false, nil
	}
	return false, errors.New("expected a boolean")
}`,
	},
	{
		name:    "tangoInt32",
		needs:   []string{"tangoInt64"},
		imports: []string{"encoding/json", "fmt", "math"},
		source: `func tangoInt32(raw json.RawMessage) (int32, error) {
	number, err := tangoInt64(raw)
	if err != nil {
		return 0, err
	}
	if number < math.MinInt32 || number > math.MaxInt32 {
		return 0, fmt.Errorf("integer %d is outside the int32 range", number)
	}
	return int32(number), nil
}`,
	},
	{
		name:    "tangoInt64",
		imports: []string{"bytes", "encoding/json", "errors", "fmt", "math", "strconv"},
		source: `// any spelling of an integral value counts, as it does for JSON.parse
func tangoInt64(raw json.RawMessage) (int64, error) {
	text := string(bytes.TrimSpace(raw))
	if text == "" || (text[0] != '-' && (text[0] < '0' || text[0] > '9')) {
		return 0, errors.New("expected an integer")
	}
	number, err := strconv.ParseInt(text, 10, 64)
	if err == nil {
		return number, nil
	}
	if errors.Is(err, strconv.ErrRange) {
		return 0, fmt.Errorf("integer %s is out of range", text)
	}
	spelled, err := strconv.ParseFloat(text, 64)
	if err != nil {
		return 0, fmt.Errorf("integer %s is out of range", text)
	}
	if spelled != math.Trunc(spelled) {
		return 0, fmt.Errorf("number %s is not an integer", text)
	}
	if spelled < -9223372036854775808 || spelled >= 9223372036854775808 {
		return 0, fmt.Errorf("integer %s is out of range", text)
	}
	return int64(spelled), nil
}`,
	},
	{
		name:    "tangoFloat64",
		imports: []string{"bytes", "encoding/json", "errors", "fmt", "strconv"},
		source: `func tangoFloat64(raw json.RawMessage) (float64, error) {
	text := string(bytes.TrimSpace(raw))
	if text == "" || (text[0] != '-' && (text[0] < '0' || text[0] > '9')) {
		return 0, errors.New("expected a number")
	}
	number, err := strconv.ParseFloat(text, 64)
	if err != nil {
		return 0, fmt.Errorf("number %s is out of range", text)
	}
	return number, nil
}`,
	},
	{
		name:    "tangoDateTime",
		needs:   []string{"tangoString"},
		imports: []string{"encoding/json", "fmt", "regexp", "time"},
		source: strings.ReplaceAll(`var tangoDateTimePattern = regexp.MustCompile(`+"`{{pattern}}`"+`)

func tangoDateTime(raw json.RawMessage) (time.Time, error) {
	text, err := tangoString(raw)
	if err != nil {
		return time.Time{}, err
	}
	if !tangoDateTimePattern.MatchString(text) {
		return time.Time{}, fmt.Errorf("date-time %q must look like 2024-01-15T10:30:00Z", text)
	}
	parsed, err := time.Parse(time.RFC3339Nano, text)
	if err != nil {
		return time.Time{}, fmt.Errorf("date-time %q is not a real instant", text)
	}
	// other runtimes cannot hold a year outside 0000 to 9999
	if year := parsed.UTC().Year(); year < 0 || year > 9999 {
		return time.Time{}, fmt.Errorf("date-time %q is outside the years 0000 to 9999", text)
	}
	return parsed, nil
}`, "{{pattern}}", wire.DateTimePattern),
	},
	{
		name:    "tangoCheckDateTime",
		imports: []string{"fmt", "time"},
		source: `// same year rule and wording as tangoDateTime, for a value about to be written
func tangoCheckDateTime(value time.Time) error {
	if year := value.UTC().Year(); year < 0 || year > 9999 {
		return fmt.Errorf("date-time %q is outside the years 0000 to 9999", value.Format(time.RFC3339Nano))
	}
	return nil
}`,
	},
	{
		name:    "tangoIsNil",
		imports: []string{"reflect"},
		source: `// a nil pointer inside a union value is as absent as a nil interface
func tangoIsNil(value any) bool {
	if value == nil {
		return true
	}
	reflected := reflect.ValueOf(value)
	return reflected.Kind() == reflect.Pointer && reflected.IsNil()
}`,
	},
	{
		name:    "tangoAt",
		imports: []string{"errors"},
		source: `// tangoPathError carries the property path that led to a decode error
type tangoPathError struct {
	path    string
	message string
}

func (e *tangoPathError) Error() string {
	return e.path + ": " + e.message
}

func tangoAt(path string, err error) error {
	if path == "" {
		return err
	}
	var inner *tangoPathError
	if errors.As(err, &inner) {
		separator := "."
		if inner.path[0] == '[' {
			separator = ""
		}
		return &tangoPathError{path: path + separator + inner.path, message: inner.message}
	}
	return &tangoPathError{path: path, message: err.Error()}
}`,
	},
	{
		name: "tangoJoin",
		source: `func tangoJoin(path, name string) string {
	if path == "" {
		return name
	}
	return path + "." + name
}`,
	},
	{
		name:    "tangoIsUUID",
		imports: []string{"regexp"},
		source: strings.ReplaceAll(`var tangoUUIDPattern = regexp.MustCompile(`+"`{{pattern}}`"+`)

func tangoIsUUID(text string) bool {
	return tangoUUIDPattern.MatchString(text)
}`, "{{pattern}}", wire.UUIDPattern),
	},
}

// also marks the helpers it calls
func (e *emitter) useHelper(name string) {
	if e.helpers[name] {
		return
	}
	if e.helpers == nil {
		e.helpers = map[string]bool{}
	}
	e.helpers[name] = true
	for _, candidate := range helpers {
		if candidate.name != name {
			continue
		}
		for _, needed := range candidate.needs {
			e.useHelper(needed)
		}
		e.use(candidate.imports...)
	}
}

func (e *emitter) use(paths ...string) {
	if e.std == nil {
		e.std = map[string]bool{}
	}
	for _, path := range paths {
		e.std[path] = true
	}
}

func (e *emitter) helperSource() string {
	var source strings.Builder
	for _, candidate := range helpers {
		if e.helpers[candidate.name] {
			source.WriteString(candidate.source + "\n\n")
		}
	}
	return source.String()
}

// refuses data nested deeper than the limit before any of it is decoded; zero is the value returned with the error
func (e *emitter) depthCheck(decl model.Decl, zero string) {
	if !e.recursive[decl.Name] {
		return
	}
	e.useHelper("tangoDepth")
	e.use("errors")
	fmt.Fprintf(&e.body, "if tangoDepth(data) > %[1]d {\nreturn %[2]serrors.New(\"nesting is deeper than %[1]d levels\")\n}\n", wire.MaxDepth, zero)
}

func (e *emitter) jsonMethods(decl model.Decl) error {
	switch typed := decl.Type.(type) {
	case model.Object:
		return e.objectJSON(decl, typed)
	case model.Enum:
		e.enumJSON(decl)
		return nil
	}
	return e.definedJSON(decl)
}

func (e *emitter) enumJSON(decl model.Decl) {
	e.useHelper("tangoString")
	e.use("encoding/json")
	fmt.Fprintf(&e.body, `func (v *%[1]s) UnmarshalJSON(data []byte) error {
	value, err := tangoString(data)
	if err != nil {
		return err
	}
	*v = %[1]s(value)
	return nil
}

func (v %[1]s) MarshalJSON() ([]byte, error) {
	return json.Marshal(string(v))
}

`, decl.Name)
}

// declarations that are a primitive, array, map, or ref
func (e *emitter) definedJSON(decl model.Decl) error {
	underlying, err := e.typeExpr(decl.Type)
	if err != nil {
		return err
	}
	e.use("encoding/json")
	fmt.Fprintf(&e.body, "func (v *%s) UnmarshalJSON(data []byte) error {\n", decl.Name)
	e.depthCheck(decl, "")
	fmt.Fprintf(&e.body, "var value %s\n", underlying)
	if err := e.decodeInto(&e.body, decl.Type, "data", "value", `""`, 0); err != nil {
		return err
	}
	fmt.Fprintf(&e.body, "*v = %s(value)\nreturn nil\n}\n\n", decl.Name)

	fmt.Fprintf(&e.body, "func (v %s) MarshalJSON() ([]byte, error) {\n", decl.Name)
	switch decl.Type.(type) {
	case model.Array:
		e.body.WriteString("if v == nil {\nreturn []byte(\"[]\"), nil\n}\n")
	case model.Map:
		e.body.WriteString("if v == nil {\nreturn []byte(\"{}\"), nil\n}\n")
	}
	if holdsDateTime(decl.Type) {
		fail := func(path string) string { return fmt.Sprintf("return nil, tangoAt(%s, err)\n", path) }
		var checks bytes.Buffer
		e.dateTimeChecks(&checks, decl.Type, "value", `""`, 0, fail)
		fmt.Fprintf(&e.body, "value := %s(v)\n%s", underlying, checks.String())
	}
	if needsElementEncoder(e.spec, decl.Type) {
		encoder, err := e.collectionEncoder(decl.Type)
		if err != nil {
			return err
		}
		fmt.Fprintf(&e.body, "return %s(%s(v))\n}\n\n", encoder, underlying)
		return nil
	}
	fmt.Fprintf(&e.body, "return json.Marshal(%s(v))\n}\n\n", underlying)
	return nil
}

func (e *emitter) objectJSON(decl model.Decl, object model.Object) error {
	e.use("encoding/json")
	e.useHelper("tangoObject")
	fmt.Fprintf(&e.body, "func (v *%s) UnmarshalJSON(data []byte) error {\n", decl.Name)
	e.depthCheck(decl, "")
	if len(object.Fields) == 0 {
		fmt.Fprintf(&e.body, "if _, err := tangoObject(data); err != nil {\nreturn err\n}\n*v = %s{}\nreturn nil\n}\n\n", decl.Name)
	} else {
		fmt.Fprintf(&e.body, "fields, err := tangoObject(data)\nif err != nil {\nreturn err\n}\nvar result %s\n", decl.Name)
		for _, field := range object.Fields {
			if err := e.fieldDecode(field); err != nil {
				return err
			}
		}
		e.body.WriteString("*v = result\nreturn nil\n}\n\n")
	}
	return e.objectMarshal(decl, object)
}

func (e *emitter) fieldDecode(field model.Field) error {
	if literal, isLiteral := field.Type.(model.Literal); isLiteral {
		e.literalDecode(field, literal)
		return nil
	}
	e.useHelper("tangoAt")
	e.useHelper("tangoIsNull")
	e.use("errors")
	name := strconv.Quote(field.Name)
	dest := "result." + naming.GoField(field.Name)
	missing := strconv.Quote(fmt.Sprintf("missing required property %q", field.Name))
	notNull := strconv.Quote(fmt.Sprintf("property %q must not be null", field.Name))

	var assign bytes.Buffer
	if err := e.assign(&assign, field, dest, name); err != nil {
		return err
	}

	fmt.Fprintf(&e.body, "{\nraw, present := fields[%s]\n", name)
	switch {
	case field.Required && !field.Nullable:
		fmt.Fprintf(&e.body, "if !present {\nreturn tangoAt(%s, errors.New(%s))\n}\n", name, missing)
		fmt.Fprintf(&e.body, "if tangoIsNull(raw) {\nreturn tangoAt(%s, errors.New(%s))\n}\n", name, notNull)
		e.body.Write(assign.Bytes())
	case field.Required:
		fmt.Fprintf(&e.body, "if !present {\nreturn tangoAt(%s, errors.New(%s))\n}\n", name, missing)
		e.body.WriteString("if !tangoIsNull(raw) {\n")
		e.body.Write(assign.Bytes())
		e.body.WriteString("}\n")
	case !field.Nullable:
		e.body.WriteString("if present {\n")
		fmt.Fprintf(&e.body, "if tangoIsNull(raw) {\nreturn tangoAt(%s, errors.New(%s))\n}\n", name, notNull)
		e.body.Write(assign.Bytes())
		e.body.WriteString("}\n")
	default:
		base, err := e.typeExpr(field.Type)
		if err != nil {
			return err
		}
		e.usesTango = true
		fmt.Fprintf(&e.body, "if present {\nif tangoIsNull(raw) {\n%s = tango.NewNullNullable[%s]()\n} else {\n", dest, base)
		e.body.Write(assign.Bytes())
		e.body.WriteString("}\n}\n")
	}
	e.body.WriteString("}\n")
	return nil
}

// follows the field's wrapping
func (e *emitter) assign(out *bytes.Buffer, field model.Field, dest, path string) error {
	wrap := e.fieldWrap(field)
	if wrap == wrapNone {
		return e.decodeInto(out, field.Type, "raw", dest, path, 0)
	}
	base, err := e.typeExpr(field.Type)
	if err != nil {
		return err
	}
	fmt.Fprintf(out, "var value %s\n", base)
	if err := e.decodeInto(out, field.Type, "raw", "value", path, 0); err != nil {
		return err
	}
	if wrap == wrapPointer {
		fmt.Fprintf(out, "%s = &value\n", dest)
		return nil
	}
	e.usesTango = true
	fmt.Fprintf(out, "%s = tango.NewNullableWithValue(value)\n", dest)
	return nil
}

var scalarDecoders = map[model.PrimitiveKind]string{
	model.String:   "tangoString",
	model.UUID:     "tangoString",
	model.Boolean:  "tangoBool",
	model.Int32:    "tangoInt32",
	model.Int64:    "tangoInt64",
	model.Float64:  "tangoFloat64",
	model.DateTime: "tangoDateTime",
}

// dest must be addressable; path is a Go expression for the error prefix; depth keeps nested decoder names apart
func (e *emitter) decodeInto(out *bytes.Buffer, t model.Type, raw, dest, path string, depth int) error {
	e.useHelper("tangoAt")
	switch typed := t.(type) {
	case model.Primitive:
		if typed.Kind == model.Date {
			e.usesTango = true
			fmt.Fprintf(out, "if err := %s.UnmarshalJSON(%s); err != nil {\nreturn tangoAt(%s, err)\n}\n", dest, raw, path)
			return nil
		}
		decoder := scalarDecoders[typed.Kind]
		e.useHelper(decoder)
		fmt.Fprintf(out, "{\ndecoded%[1]d, err := %[2]s(%[3]s)\nif err != nil {\nreturn tangoAt(%[4]s, err)\n}\n%[5]s = decoded%[1]d\n}\n",
			depth, decoder, raw, path, dest)
		return nil
	case model.Ref:
		if union, isUnion := e.unionDecl(typed); isUnion {
			fmt.Fprintf(out, "{\ndecoded%[1]d, err := %[2]s(%[3]s)\nif err != nil {\nreturn tangoAt(%[4]s, err)\n}\n%[5]s = decoded%[1]d\n}\n",
				depth, naming.GoUnionDecoder(union.Name), raw, path, dest)
			return nil
		}
		fmt.Fprintf(out, "if err := %s.UnmarshalJSON(%s); err != nil {\nreturn tangoAt(%s, err)\n}\n", dest, raw, path)
		return nil
	case model.Array:
		return e.decodeArray(out, typed, raw, dest, path, depth)
	case model.Map:
		return e.decodeMap(out, typed, raw, dest, path, depth)
	}
	return fmt.Errorf("goemit: cannot decode %T", t)
}

func (e *emitter) nullElement(out *bytes.Buffer, item, path string) {
	e.useHelper("tangoIsNull")
	e.use("errors")
	fmt.Fprintf(out, "if tangoIsNull(%s) {\nreturn tangoAt(%s, errors.New(\"must not be null\"))\n}\n", item, path)
}

func (e *emitter) decodeArray(out *bytes.Buffer, array model.Array, raw, dest, path string, depth int) error {
	e.useHelper("tangoArray")
	e.use("fmt")
	sliceType, err := e.typeExpr(array)
	if err != nil {
		return err
	}
	elementPath := fmt.Sprintf(`fmt.Sprintf("%%s[%%d]", %s, index%d)`, path, depth)
	fmt.Fprintf(out, "{\nitems%[1]d, err := tangoArray(%[2]s)\nif err != nil {\nreturn tangoAt(%[3]s, err)\n}\nelements%[1]d := make(%[4]s, len(items%[1]d))\nfor index%[1]d, item%[1]d := range items%[1]d {\n",
		depth, raw, path, sliceType)
	e.nullElement(out, fmt.Sprintf("item%d", depth), elementPath)
	if err := e.decodeInto(out, array.Elem, fmt.Sprintf("item%d", depth), fmt.Sprintf("elements%[1]d[index%[1]d]", depth), elementPath, depth+1); err != nil {
		return err
	}
	fmt.Fprintf(out, "}\n%s = elements%d\n}\n", dest, depth)
	return nil
}

func (e *emitter) decodeMap(out *bytes.Buffer, mapType model.Map, raw, dest, path string, depth int) error {
	e.useHelper("tangoObject")
	e.use("fmt", "maps", "slices")
	goType, err := e.typeExpr(mapType)
	if err != nil {
		return err
	}
	valueType, err := e.typeExpr(mapType.Value)
	if err != nil {
		return err
	}
	entryPath := fmt.Sprintf(`fmt.Sprintf("%%s[%%q]", %s, key%d)`, path, depth)
	// sorted keys make which error comes first the same on every run
	fmt.Fprintf(out, "{\nentries%[1]d, err := tangoObject(%[2]s)\nif err != nil {\nreturn tangoAt(%[3]s, err)\n}\nvalues%[1]d := make(%[4]s, len(entries%[1]d))\nfor _, key%[1]d := range slices.Sorted(maps.Keys(entries%[1]d)) {\nitem%[1]d := entries%[1]d[key%[1]d]\n",
		depth, raw, path, goType)
	e.use("errors")
	fmt.Fprintf(out, "if key%d == \"__proto__\" {\nreturn tangoAt(%s, errors.New(`key \"__proto__\" is not allowed`))\n}\n", depth, path)
	e.nullElement(out, fmt.Sprintf("item%d", depth), entryPath)
	fmt.Fprintf(out, "var value%d %s\n", depth, valueType)
	if err := e.decodeInto(out, mapType.Value, fmt.Sprintf("item%d", depth), fmt.Sprintf("value%d", depth), entryPath, depth+1); err != nil {
		return err
	}
	fmt.Fprintf(out, "values%[1]d[key%[1]d] = value%[1]d\n}\n%[2]s = values%[1]d\n}\n", depth, dest)
	return nil
}

func (e *emitter) objectMarshal(decl model.Decl, object model.Object) error {
	fmt.Fprintf(&e.body, "func (v %s) MarshalJSON() ([]byte, error) {\n", decl.Name)
	if len(object.Fields) == 0 {
		e.body.WriteString("return []byte(\"{}\"), nil\n}\n\n")
		return nil
	}
	e.use("bytes", "encoding/json")
	e.useHelper("tangoAt")
	e.body.WriteString(`var buffer bytes.Buffer
buffer.WriteByte('{')
var failure error
write := func(name string, value any) {
	if failure != nil {
		return
	}
	encoded, err := json.Marshal(value)
	if err != nil {
		failure = tangoAt(name, err)
		return
	}
	// a string always marshals
	key, _ := json.Marshal(name)
	if buffer.Len() > 1 {
		buffer.WriteByte(',')
	}
	buffer.Write(key)
	buffer.WriteByte(':')
	buffer.Write(encoded)
}
`)
	for _, field := range object.Fields {
		if err := e.fieldEncode(field); err != nil {
			return err
		}
	}
	e.body.WriteString("if failure != nil {\nreturn nil, failure\n}\nbuffer.WriteByte('}')\nreturn buffer.Bytes(), nil\n}\n\n")
	return nil
}

func (e *emitter) fieldEncode(field model.Field) error {
	if literal, isLiteral := field.Type.(model.Literal); isLiteral {
		fmt.Fprintf(&e.body, "write(%s, %s)\n", strconv.Quote(field.Name), strconv.Quote(literal.Value))
		return nil
	}
	name := strconv.Quote(field.Name)
	access := "v." + naming.GoField(field.Name)
	e.fieldDateTimeCheck(field, name, access)
	switch wrap := e.fieldWrap(field); {
	case wrap == wrapNullable:
		fmt.Fprintf(&e.body, "if %s.IsSpecified() {\n", access)
		_, isUnion := e.unionDecl(field.Type)
		if !isCollection(field.Type) && !isUnion {
			fmt.Fprintf(&e.body, "write(%s, %s)\n}\n", name, access)
			return nil
		}
		fmt.Fprintf(&e.body, "if inner, present := %s.Get(); present {\n", access)
		if isUnion {
			e.use("errors")
			fmt.Fprintf(&e.body, "if %s {\nif failure == nil {\nfailure = tangoAt(%s, errors.New(\"must not be nil\"))\n}\n} else {\nwrite(%s, inner)\n}\n",
				e.nilCheck(field.Type, "inner"), name, name)
		} else if err := e.writeEncoded(field, name, "inner"); err != nil {
			return err
		}
		fmt.Fprintf(&e.body, "} else {\nwrite(%s, nil)\n}\n}\n", name)
	case !field.Required:
		fmt.Fprintf(&e.body, "if %s {\n", e.presentCheck(field.Type, access))
		if err := e.writeValue(field, name, access); err != nil {
			return err
		}
		e.body.WriteString("}\n")
	case field.Nullable && wrap == wrapNone:
		// a named array or map would otherwise encode its nil as empty
		fmt.Fprintf(&e.body, "if %s {\nwrite(%s, nil)\n} else {\n", e.nilCheck(field.Type, access), name)
		if err := e.writeValue(field, name, access); err != nil {
			return err
		}
		e.body.WriteString("}\n")
	case field.Nullable:
		fmt.Fprintf(&e.body, "write(%s, %s)\n", name, access)
	default:
		return e.encodeRequired(field, name, access)
	}
	return nil
}

// a nil inline array or map goes out empty, because the decoder refuses null
func (e *emitter) encodeRequired(field model.Field, name, access string) error {
	switch field.Type.(type) {
	case model.Array, model.Map:
		if needsElementEncoder(e.spec, field.Type) {
			return e.writeValue(field, name, access)
		}
		goType, err := e.typeExpr(field.Type)
		if err != nil {
			return err
		}
		fmt.Fprintf(&e.body, "if %s == nil {\nwrite(%s, %s{})\n} else {\nwrite(%s, %s)\n}\n", access, name, goType, name, access)
		return nil
	}
	if _, isUnion := e.unionDecl(field.Type); isUnion {
		e.use("errors")
		fmt.Fprintf(&e.body, "if %[4]s {\nif failure == nil {\nfailure = tangoAt(%[2]s, errors.New(%[3]s))\n}\n} else {\nwrite(%[2]s, %[1]s)\n}\n",
			access, name, strconv.Quote(fmt.Sprintf("property %q is required", field.Name)), e.nilCheck(field.Type, access))
		return nil
	}
	fmt.Fprintf(&e.body, "write(%s, %s)\n", name, access)
	return nil
}

// an array or map inside an array or map is encoded element by element so no nested nil becomes null
func (e *emitter) writeValue(field model.Field, name, access string) error {
	if !needsElementEncoder(e.spec, field.Type) {
		fmt.Fprintf(&e.body, "write(%s, %s)\n", name, access)
		return nil
	}
	return e.writeEncoded(field, name, access)
}

func (e *emitter) writeEncoded(field model.Field, name, access string) error {
	encoder, err := e.collectionEncoder(field.Type)
	if err != nil {
		return err
	}
	fmt.Fprintf(&e.body, "if encoded, err := %s(%s); err != nil {\nif failure == nil {\nfailure = tangoAt(%s, err)\n}\n} else {\nwrite(%s, json.RawMessage(encoded))\n}\n",
		encoder, access, name, name)
	return nil
}

func isCollection(t model.Type) bool {
	switch t.(type) {
	case model.Array, model.Map:
		return true
	}
	return false
}

// a union also counts a nil pointer to one of its variants
func (e *emitter) nilCheck(t model.Type, access string) string {
	if _, isUnion := e.unionDecl(t); isUnion {
		e.useHelper("tangoIsNil")
		return "tangoIsNil(" + access + ")"
	}
	return access + " == nil"
}

// negation of nilCheck
func (e *emitter) presentCheck(t model.Type, access string) string {
	if _, isUnion := e.unionDecl(t); isUnion {
		e.useHelper("tangoIsNil")
		return "!tangoIsNil(" + access + ")"
	}
	return access + " != nil"
}

// nested collections, or union elements that must not be nil
func needsElementEncoder(spec *model.Spec, t model.Type) bool {
	return hasNestedCollection(t) || holdsUnion(spec, t)
}

// innermost element is a union
func holdsUnion(spec *model.Spec, t model.Type) bool {
	var elem model.Type
	switch typed := t.(type) {
	case model.Array:
		elem = typed.Elem
	case model.Map:
		elem = typed.Value
	default:
		return false
	}
	if isCollection(elem) {
		return holdsUnion(spec, elem)
	}
	ref, isRef := elem.(model.Ref)
	if !isRef {
		return false
	}
	decl, found := spec.Lookup(ref.Name)
	if !found {
		return false
	}
	_, isUnion := decl.Type.(model.Union)
	return isUnion
}

// a Ref element encodes through its own MarshalJSON
func hasNestedCollection(t model.Type) bool {
	switch typed := t.(type) {
	case model.Array:
		return isCollection(typed.Elem)
	case model.Map:
		return isCollection(typed.Value)
	}
	return false
}

// writes a nil one at any depth as [] or {}; a nil union element is refused, naming its position
func (e *emitter) collectionEncoder(t model.Type) (string, error) {
	goType, err := e.typeExpr(t)
	if err != nil {
		return "", err
	}
	e.use("encoding/json")
	empty, parts, keyPath := `"[]"`, "[]json.RawMessage", `fmt.Sprintf("[%d]", key)`
	var elem model.Type
	switch typed := t.(type) {
	case model.Array:
		elem = typed.Elem
	case model.Map:
		empty, parts, elem = `"{}"`, "map[string]json.RawMessage", typed.Value
		keyPath = `fmt.Sprintf("[%q]", key)`
	default:
		return "", fmt.Errorf("goemit: %T is not an array or map", t)
	}
	head := fmt.Sprintf("func(value %s) ([]byte, error) {\nif value == nil {\nreturn []byte(%s), nil\n}\n", goType, empty)
	unions := holdsUnion(e.spec, t)
	if !isCollection(elem) && !unions {
		return head + "return json.Marshal(value)\n}", nil
	}

	var encode string
	if isCollection(elem) {
		inner, err := e.collectionEncoder(elem)
		if err != nil {
			return "", err
		}
		encode = fmt.Sprintf("encoded, err := %s(item)\n", inner)
	} else {
		e.useHelper("tangoIsNil")
		e.use("errors")
		encode = "if tangoIsNil(item) {\nreturn nil, tangoAt(" + keyPath + ", errors.New(\"must not be nil\"))\n}\nencoded, err := json.Marshal(item)\n"
	}
	failure := "return nil, err"
	if unions {
		e.use("fmt")
		failure = "return nil, tangoAt(" + keyPath + ", err)"
	}
	loop := "for key, item := range value {\n"
	if _, isMap := t.(model.Map); isMap && unions {
		// sorted keys make which nil is reported the same on every run
		e.use("maps", "slices")
		loop = "for _, key := range slices.Sorted(maps.Keys(value)) {\nitem := value[key]\n"
	}
	return head + fmt.Sprintf("parts := make(%s, len(value))\n%s%sif err != nil {\n%s\n}\nparts[key] = encoded\n}\nreturn json.Marshal(parts)\n}",
		parts, loop, encode, failure), nil
}
