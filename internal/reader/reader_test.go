package reader

import (
	"reflect"
	"strings"
	"testing"

	"github.com/ekkolyth/tango/internal/diag"
	"github.com/ekkolyth/tango/internal/model"
)

const schemasHeader = "openapi: 3.1.0\ncomponents:\n  schemas:\n"

func read(t *testing.T, source string) (*model.Spec, diag.List) {
	t.Helper()
	spec, diagnostics := Read("api.yaml", []byte(source))
	if spec == nil {
		t.Fatal("Read returned a nil Spec")
	}
	return spec, diagnostics
}

func schemaDoc(body string) string {
	return schemasHeader + "    T: " + body + "\n"
}

// 1-based line and column of the skip-th occurrence of marker
func locate(t *testing.T, source, marker string, skip int) (int, int) {
	t.Helper()
	offset := 0
	for range skip + 1 {
		index := strings.Index(source[offset:], marker)
		if index < 0 {
			t.Fatalf("marker %q occurrence %d not found in %q", marker, skip, source)
		}
		offset += index + len(marker)
	}
	offset -= len(marker)
	before := source[:offset]
	line := strings.Count(before, "\n") + 1
	return line, offset - strings.LastIndex(before, "\n")
}

func ptr[T any](value T) *T { return &value }

func clearPositions(declType model.Type) model.Type {
	switch typed := declType.(type) {
	case model.Primitive:
		typed.Pos = model.Pos{}
		typed.PatternPos = model.Pos{}
		return typed
	case model.Array:
		typed.Pos = model.Pos{}
		typed.Elem = clearPositions(typed.Elem)
		return typed
	case model.Map:
		typed.Value = clearPositions(typed.Value)
		return typed
	case model.Object:
		fields := make([]model.Field, len(typed.Fields))
		for index, current := range typed.Fields {
			current.Pos = model.Pos{}
			current.Type = clearPositions(current.Type)
			fields[index] = current
		}
		typed.Fields = fields
		return typed
	case model.Union:
		typed.Pos = model.Pos{}
		variants := make([]model.Ref, len(typed.Variants))
		for index, variant := range typed.Variants {
			variant.Pos = model.Pos{}
			variants[index] = variant
		}
		typed.Variants = variants
		return typed
	case model.Ref:
		typed.Pos = model.Pos{}
		return typed
	}
	return declType
}

func TestReadAcceptsPrimitives(t *testing.T) {
	tests := []struct {
		name        string
		schema      string
		expected    model.Primitive
		expectedDoc string
	}{
		{name: "string", schema: `{type: string}`, expected: model.Primitive{Kind: model.String}, expectedDoc: ""},
		{name: "string with description", schema: `{type: string, description: d}`, expected: model.Primitive{Kind: model.String}, expectedDoc: "d"},
		{
			name:        "string rules",
			schema:      `{type: string, minLength: 1, maxLength: 9, pattern: "^a"}`,
			expected:    model.Primitive{Kind: model.String, MinLength: ptr(1), MaxLength: ptr(9), Pattern: ptr("^a")},
			expectedDoc: "",
		},
		{name: "date-time", schema: `{type: string, format: date-time}`, expected: model.Primitive{Kind: model.DateTime}, expectedDoc: ""},
		{name: "date", schema: `{type: string, format: date}`, expected: model.Primitive{Kind: model.Date}, expectedDoc: ""},
		{name: "uuid", schema: `{type: string, format: uuid}`, expected: model.Primitive{Kind: model.UUID}, expectedDoc: ""},
		{name: "boolean", schema: `{type: boolean}`, expected: model.Primitive{Kind: model.Boolean}, expectedDoc: ""},
		{name: "int32", schema: `{type: integer, format: int32}`, expected: model.Primitive{Kind: model.Int32}, expectedDoc: ""},
		{name: "int64", schema: `{type: integer, format: int64}`, expected: model.Primitive{Kind: model.Int64}, expectedDoc: ""},
		{name: "double", schema: `{type: number, format: double}`, expected: model.Primitive{Kind: model.Float64}, expectedDoc: ""},
		{
			name:        "integer bounds",
			schema:      `{type: integer, format: int32, minimum: 1, exclusiveMaximum: 10}`,
			expected:    model.Primitive{Kind: model.Int32, Minimum: ptr(model.Number("1")), ExclusiveMaximum: ptr(model.Number("10"))},
			expectedDoc: "",
		},
		{
			name:   "all four number bounds keep their spelling",
			schema: `{type: number, format: double, minimum: -0.5, maximum: 1e3, exclusiveMinimum: -1, exclusiveMaximum: 2.50}`,
			expected: model.Primitive{
				Kind:             model.Float64,
				Minimum:          ptr(model.Number("-0.5")),
				Maximum:          ptr(model.Number("1e3")),
				ExclusiveMinimum: ptr(model.Number("-1")),
				ExclusiveMaximum: ptr(model.Number("2.50")),
			},
			expectedDoc: "",
		},
		{name: "zero length", schema: `{type: string, minLength: 0}`, expected: model.Primitive{Kind: model.String, MinLength: ptr(0)}, expectedDoc: ""},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			spec, diagnostics := read(t, schemaDoc(test.schema))
			if len(diagnostics) != 0 {
				t.Fatalf("diagnostics = %v, expected none", diagnostics)
			}
			decl, ok := spec.Lookup("T")
			if !ok {
				t.Fatal("declaration T not found")
			}
			if got := clearPositions(decl.Type); !reflect.DeepEqual(got, test.expected) {
				t.Errorf("Type = %#v, expected %#v", got, test.expected)
			}
			if decl.Doc != test.expectedDoc {
				t.Errorf("Doc = %q, expected %q", decl.Doc, test.expectedDoc)
			}
		})
	}
}

func TestReadRecordsPositions(t *testing.T) {
	source := schemaDoc(`{type: string, pattern: "^a"}`)
	spec, diagnostics := read(t, source)
	if len(diagnostics) != 0 {
		t.Fatalf("diagnostics = %v, expected none", diagnostics)
	}
	decl, _ := spec.Lookup("T")
	primitive := decl.Type.(model.Primitive)

	declLine, declCol := locate(t, source, "T:", 0)
	schemaLine, schemaCol := locate(t, source, "{type", 0)
	patternLine, patternCol := locate(t, source, `"^a"`, 0)

	if expected := (model.Pos{Line: declLine, Col: declCol}); decl.Pos != expected {
		t.Errorf("Decl.Pos = %v, expected %v", decl.Pos, expected)
	}
	if expected := (model.Pos{Line: schemaLine, Col: schemaCol}); primitive.Pos != expected {
		t.Errorf("Primitive.Pos = %v, expected %v", primitive.Pos, expected)
	}
	if expected := (model.Pos{Line: patternLine, Col: patternCol}); primitive.PatternPos != expected {
		t.Errorf("PatternPos = %v, expected %v", primitive.PatternPos, expected)
	}
}

func TestReadKeepsDeclarationsInSpecOrder(t *testing.T) {
	source := schemasHeader + "    Zed: {type: string}\n    Alpha: {type: boolean}\n    Mid: {type: string, format: uuid}\n"
	spec, diagnostics := read(t, source)
	if len(diagnostics) != 0 {
		t.Fatalf("diagnostics = %v, expected none", diagnostics)
	}
	var names []string
	for _, decl := range spec.Decls {
		names = append(names, decl.Name)
	}
	if expected := []string{"Zed", "Alpha", "Mid"}; !reflect.DeepEqual(names, expected) {
		t.Errorf("names = %v, expected %v", names, expected)
	}
}

func TestReadIgnoresOtherTopLevelAndComponentsKeys(t *testing.T) {
	source := `openapi: 3.1.0
info: {title: x, version: "1"}
paths: {}
components:
  securitySchemes: {}
  schemas:
    T: {type: string}
`
	spec, diagnostics := read(t, source)
	if len(diagnostics) != 0 {
		t.Fatalf("diagnostics = %v, expected none", diagnostics)
	}
	if _, ok := spec.Lookup("T"); !ok {
		t.Error("declaration T not found")
	}
}

func TestReadRefusals(t *testing.T) {
	tests := []struct {
		name     string
		source   string
		marker   string
		skip     int
		expected string
	}{
		{name: "scalar document", source: "just text\n", marker: "just", skip: 0, expected: "spec must be a YAML mapping"},
		{name: "list document", source: "- a\n", marker: "- a", skip: 0, expected: "spec must be a YAML mapping"},
		{
			name: "missing openapi", source: "components:\n  schemas: {}\n", marker: "components", skip: 0,
			expected: `missing "openapi"; TanGo reads OpenAPI 3.1 only`,
		},
		{
			name: "openapi 3.0.3", source: "openapi: 3.0.3\ncomponents:\n  schemas: {}\n", marker: "3.0.3", skip: 0,
			expected: "OpenAPI 3.0.3 is not supported; TanGo reads OpenAPI 3.1 only",
		},
		{
			name: "missing components", source: "openapi: 3.1.0\n", marker: "openapi", skip: 0,
			expected: `missing "components.schemas"; there is nothing to generate`,
		},
		{
			name: "components without schemas", source: "openapi: 3.1.0\ncomponents: {}\n", marker: "{}", skip: 0,
			expected: `missing "components.schemas"; there is nothing to generate`,
		},
		{
			name: "schemas not a mapping", source: "openapi: 3.1.0\ncomponents:\n  schemas: [a]\n", marker: "[a]", skip: 0,
			expected: `missing "components.schemas"; there is nothing to generate`,
		},
		{
			name: "lowercase declaration name", source: schemasHeader + "    user: {type: string}\n", marker: "user", skip: 0,
			expected: `schema name "user" must be PascalCase: a capital letter, then letters and digits`,
		},
		{
			name: "underscore declaration name", source: schemasHeader + "    My_Type: {type: string}\n", marker: "My_Type", skip: 0,
			expected: `schema name "My_Type" must be PascalCase: a capital letter, then letters and digits`,
		},
		{name: "schema is a scalar", source: schemaDoc(`5`), marker: "5", skip: 0, expected: "schema must be a mapping"},
		{name: "schema is a list", source: schemaDoc(`[a]`), marker: "[a]", skip: 0, expected: "schema must be a mapping"},
		{
			name: "no type", source: schemaDoc(`{description: d}`), marker: "{description", skip: 0,
			expected: `schema has no "type"; every schema must state one`,
		},
		{
			name: "integer without format", source: schemaDoc(`{type: integer}`), marker: "integer", skip: 0,
			expected: `integer needs "format: int32" or "format: int64"`,
		},
		{name: "number without format", source: schemaDoc(`{type: number}`), marker: "number", skip: 0, expected: `number needs "format: double"`},
		{
			name: "number float", source: schemaDoc(`{type: number, format: float}`), marker: "float", skip: 0,
			expected: `number format "float" is not supported; use double`,
		},
		{
			name: "integer int16", source: schemaDoc(`{type: integer, format: int16}`), marker: "int16", skip: 0,
			expected: `integer format "int16" is not supported; use int32 or int64`,
		},
		{
			name: "string email", source: schemaDoc(`{type: string, format: email}`), marker: "email", skip: 0,
			expected: `string format "email" is not supported; use date-time, date, or uuid, or no format`,
		},
		{
			name: "minLength on a formatted string", source: schemaDoc(`{type: string, format: uuid, minLength: 1}`), marker: "minLength", skip: 0,
			expected: `"minLength" only applies to a string with no format`,
		},
		{
			name: "pattern on a formatted string", source: schemaDoc(`{type: string, format: date, pattern: x}`), marker: "pattern", skip: 0,
			expected: `"pattern" only applies to a string with no format`,
		},
		{name: "minimum on boolean", source: schemaDoc(`{type: boolean, minimum: 1}`), marker: "minimum", skip: 0, expected: `"minimum" is not allowed on a boolean`},
		{name: "minimum on string", source: schemaDoc(`{type: string, minimum: 1}`), marker: "minimum", skip: 0, expected: `"minimum" is not allowed on a string`},
		{
			name: "minLength on integer", source: schemaDoc(`{type: integer, format: int32, minLength: 1}`), marker: "minLength", skip: 0,
			expected: `"minLength" is not allowed on an integer`,
		},
		{name: "negative minLength", source: schemaDoc(`{type: string, minLength: -1}`), marker: "-1", skip: 0, expected: `"minLength" must be a non-negative integer`},
		{name: "fractional minLength", source: schemaDoc(`{type: string, minLength: 1.5}`), marker: "1.5", skip: 0, expected: `"minLength" must be a non-negative integer`},
		{name: "quoted minLength", source: schemaDoc(`{type: string, minLength: "3"}`), marker: `"3"`, skip: 0, expected: `"minLength" must be a non-negative integer`},
		{name: "tagged quoted minLength", source: schemaDoc(`{type: string, minLength: !!int "3"}`), marker: "!!int", skip: 0, expected: `"minLength" must be a non-negative integer`},
		{
			name: "overflowing maxLength", source: schemaDoc(`{type: string, maxLength: 99999999999999999999}`), marker: "99999999999999999999", skip: 0,
			expected: `"maxLength" must be a non-negative integer`,
		},
		{name: "pattern not a string", source: schemaDoc(`{type: string, pattern: 5}`), marker: "5", skip: 0, expected: `"pattern" must be a string`},
		{name: "description not a string", source: schemaDoc(`{type: string, description: [a]}`), marker: "[a]", skip: 0, expected: `"description" must be a string`},
		{name: "null description", source: schemaDoc(`{type: string, description: ~}`), marker: "~", skip: 0, expected: `"description" must be a string`},
		{name: "integer description", source: schemaDoc(`{type: string, description: 5}`), marker: "5", skip: 0, expected: `"description" must be a string`},
		{name: "word minimum", source: schemaDoc(`{type: integer, format: int32, minimum: abc}`), marker: "abc", skip: 0, expected: `"minimum" must be a number`},
		{name: "quoted minimum", source: schemaDoc(`{type: integer, format: int32, minimum: "5"}`), marker: `"5"`, skip: 0, expected: `"minimum" must be a number`},
		{name: "tagged quoted minimum", source: schemaDoc(`{type: number, format: double, minimum: !!float "1.5"}`), marker: "!!float", skip: 0, expected: `"minimum" must be a number`},
		{name: "infinite minimum", source: schemaDoc(`{type: number, format: double, minimum: .inf}`), marker: ".inf", skip: 0, expected: `"minimum" must be a number`},
		{name: "hex minimum", source: schemaDoc(`{type: integer, format: int32, minimum: 0x1F}`), marker: "0x1F", skip: 0, expected: `"minimum" must be a number`},
		{name: "underscored minimum", source: schemaDoc(`{type: integer, format: int32, minimum: 1_000}`), marker: "1_000", skip: 0, expected: `"minimum" must be a number`},
		{name: "plus minimum", source: schemaDoc(`{type: integer, format: int32, minimum: +1}`), marker: "+1", skip: 0, expected: `"minimum" must be a number`},
		{name: "bare fraction minimum", source: schemaDoc(`{type: number, format: double, minimum: .5}`), marker: ".5", skip: 0, expected: `"minimum" must be a number`},
		{name: "leading zero maximum", source: schemaDoc(`{type: integer, format: int32, maximum: 01}`), marker: "01", skip: 0, expected: `"maximum" must be a number`},
		{name: "duplicate key in schema", source: schemaDoc(`{type: string, type: string}`), marker: "type", skip: 1, expected: `duplicate key "type"`},
		{
			name: "duplicate openapi key", source: "openapi: 3.1.0\nopenapi: 3.1.0\ncomponents:\n  schemas: {}\n", marker: "openapi", skip: 1,
			expected: `duplicate key "openapi"`,
		},
		{
			name: "duplicate components key", source: "openapi: 3.1.0\ncomponents:\n  schemas: {}\n  schemas: {}\n", marker: "schemas", skip: 1,
			expected: `duplicate key "schemas"`,
		},
		{
			name: "duplicate declaration name", source: schemasHeader + "    T: {type: string}\n    T: {type: boolean}\n", marker: "T:", skip: 1,
			expected: `duplicate key "T"`,
		},
		{
			name: "null type", source: schemaDoc(`{type: "null"}`), marker: `"null"`, skip: 0,
			expected: `type "null" is not supported on its own; write [T, "null"] on an object field`,
		},
		{
			name: "openapi version with a control character", source: "openapi: \"3.0.\\e3\"\ncomponents:\n  schemas: {}\n", marker: `"3.0.`, skip: 0,
			expected: "OpenAPI \"3.0.\\x1b3\" is not supported; TanGo reads OpenAPI 3.1 only",
		},
		{name: "title", source: schemaDoc(`{type: string, title: x}`), marker: "title", skip: 0, expected: `"title" is not part of the TanGo dialect`},
		{
			name: "anchor", source: schemasHeader + "    A: &a {type: string}\n    B: {type: string}\n", marker: "&a", skip: 0,
			expected: "YAML anchors and aliases are not supported",
		},
		{
			name: "alias", source: schemasHeader + "    A: {type: string, description: &d x}\n    B: {type: string, description: *d}\n", marker: "&d", skip: 0,
			expected: "YAML anchors and aliases are not supported",
		},
		{
			name: "anchor on schemas", source: "openapi: 3.1.0\ncomponents:\n  schemas: &s\n    A: {type: string}\n", marker: "&s", skip: 0,
			expected: "YAML anchors and aliases are not supported",
		},
		{
			name: "alias for schemas", source: "openapi: 3.1.0\nshared: &s\n  A: {type: string}\ncomponents:\n  schemas: *s\n", marker: "*s", skip: 0,
			expected: "YAML anchors and aliases are not supported",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			_, diagnostics := read(t, test.source)
			if len(diagnostics) != 1 {
				t.Fatalf("diagnostics = %v, expected exactly one", diagnostics)
			}
			line, col := locate(t, test.source, test.marker, test.skip)
			expected := diag.Diagnostic{File: "api.yaml", Line: line, Col: col, Message: test.expected}
			if diagnostics[0] != expected {
				t.Errorf("diagnostic = %v, expected %v", diagnostics[0], expected)
			}
		})
	}
}

func TestReadRefusedSchemaIsInvalidAndStillResolves(t *testing.T) {
	source := schemasHeader + "    Bad: {type: integer}\n    Good: {type: boolean}\n"
	spec, diagnostics := read(t, source)
	if len(diagnostics) != 1 {
		t.Fatalf("diagnostics = %v, expected one", diagnostics)
	}
	bad, ok := spec.Lookup("Bad")
	if !ok {
		t.Fatal("declaration Bad not found")
	}
	if _, isInvalid := bad.Type.(model.Invalid); !isInvalid {
		t.Errorf("Bad = %#v, expected model.Invalid", bad.Type)
	}
	good, _ := spec.Lookup("Good")
	if got, expected := good.Type.(model.Primitive).Kind, model.Boolean; got != expected {
		t.Errorf("Good kind = %v, expected %v", got, expected)
	}
}

func TestReadReportsEverySchemaProblem(t *testing.T) {
	source := schemasHeader + "    A: {type: integer}\n    B: {type: number}\n    C: {type: string}\n"
	_, diagnostics := read(t, source)
	if len(diagnostics) != 2 {
		t.Fatalf("diagnostics = %v, expected two", diagnostics)
	}
	if diagnostics[0].Line != 4 || diagnostics[1].Line != 5 {
		t.Errorf("diagnostic lines = %d, %d, expected 4, 5", diagnostics[0].Line, diagnostics[1].Line)
	}
}

func TestReadReportsEveryProblemInOneSchema(t *testing.T) {
	_, diagnostics := read(t, schemaDoc(`{type: string, title: x, minLength: -1}`))
	if len(diagnostics) != 2 {
		t.Fatalf("diagnostics = %v, expected two", diagnostics)
	}
	expected := []string{`"title" is not part of the TanGo dialect`, `"minLength" must be a non-negative integer`}
	for index, message := range expected {
		if diagnostics[index].Message != message {
			t.Errorf("diagnostics[%d] = %q, expected %q", index, diagnostics[index].Message, message)
		}
	}
}

func TestReadStopsAtUnsupportedOpenAPIVersion(t *testing.T) {
	source := "openapi: 3.0.3\ncomponents:\n  schemas:\n    T: {type: integer}\n"
	_, diagnostics := read(t, source)
	if len(diagnostics) != 1 {
		t.Fatalf("diagnostics = %v, expected only the version diagnostic", diagnostics)
	}
}

func TestReadYAMLSyntaxError(t *testing.T) {
	spec, diagnostics := read(t, "a: [1\n")
	if len(diagnostics) != 1 {
		t.Fatalf("diagnostics = %v, expected one", diagnostics)
	}
	got := diagnostics[0]
	if got.Line != 1 || got.Col != 4 {
		t.Errorf("position = %d:%d, expected 1:4", got.Line, got.Col)
	}
	if !strings.Contains(got.Message, "did not find expected ',' or ']'") {
		t.Errorf("message = %q, expected the YAML library's text", got.Message)
	}
	if len(spec.Decls) != 0 {
		t.Errorf("Decls = %v, expected none", spec.Decls)
	}
}

func TestReadYAMLErrorWithoutPositionIsAtOrigin(t *testing.T) {
	_, diagnostics := read(t, "")
	if len(diagnostics) != 1 {
		t.Fatalf("diagnostics = %v, expected one", diagnostics)
	}
	if diagnostics[0].Line != 1 || diagnostics[0].Col != 1 {
		t.Errorf("position = %d:%d, expected 1:1", diagnostics[0].Line, diagnostics[0].Col)
	}
}

func TestReadAcceptsComposites(t *testing.T) {
	const addressRef = `'#/components/schemas/Address'`
	const circleRef = `'#/components/schemas/Circle'`
	const squareRef = `'#/components/schemas/Square'`

	tests := []struct {
		name        string
		schema      string
		expected    model.Type
		expectedDoc string
	}{
		{name: "enum", schema: `{type: string, enum: [draft, sent]}`, expected: model.Enum{Values: []string{"draft", "sent"}}, expectedDoc: ""},
		{
			name: "enum with description", schema: `{type: string, enum: [a-b, c_d], description: d}`,
			expected: model.Enum{Values: []string{"a-b", "c_d"}}, expectedDoc: "d",
		},
		{
			name:        "array with minItems",
			schema:      `{type: array, items: {type: string}, minItems: 1}`,
			expected:    model.Array{Elem: model.Primitive{Kind: model.String}, MinItems: ptr(1)},
			expectedDoc: "",
		},
		{
			name:        "array of refs",
			schema:      `{type: array, items: {$ref: ` + addressRef + `}, maxItems: 3, description: d}`,
			expected:    model.Array{Elem: model.Ref{Name: "Address"}, MaxItems: ptr(3)},
			expectedDoc: "d",
		},
		{
			name:        "array of arrays",
			schema:      `{type: array, items: {type: array, items: {type: boolean}}}`,
			expected:    model.Array{Elem: model.Array{Elem: model.Primitive{Kind: model.Boolean}}},
			expectedDoc: "",
		},
		{
			name:        "map",
			schema:      `{type: object, additionalProperties: {type: integer, format: int32}}`,
			expected:    model.Map{Value: model.Primitive{Kind: model.Int32}},
			expectedDoc: "",
		},
		{
			name:   "map field",
			schema: `{type: object, properties: {a: {type: object, additionalProperties: {type: string}}}}`,
			expected: model.Object{Fields: []model.Field{
				{Name: "a", Type: model.Map{Value: model.Primitive{Kind: model.String}}},
			}},
			expectedDoc: "",
		},
		{
			name:   "array field",
			schema: `{type: object, properties: {a: {type: array, items: {type: string}}}}`,
			expected: model.Object{Fields: []model.Field{
				{Name: "a", Type: model.Array{Elem: model.Primitive{Kind: model.String}}},
			}},
			expectedDoc: "",
		},
		{
			name:        "map of refs",
			schema:      `{type: object, additionalProperties: {$ref: ` + addressRef + `}}`,
			expected:    model.Map{Value: model.Ref{Name: "Address"}},
			expectedDoc: "",
		},
		{
			name:   "object with required",
			schema: `{type: object, properties: {a: {type: string}, b: {type: boolean}}, required: [a]}`,
			expected: model.Object{Fields: []model.Field{
				{Name: "a", Type: model.Primitive{Kind: model.String}, Required: true},
				{Name: "b", Type: model.Primitive{Kind: model.Boolean}},
			}},
			expectedDoc: "",
		},
		{name: "object with no properties", schema: `{type: object, properties: {}}`, expected: model.Object{Fields: []model.Field{}}, expectedDoc: ""},
		{
			name:   "field order follows the spec",
			schema: `{type: object, properties: {zed: {type: string}, alpha: {type: string}}}`,
			expected: model.Object{Fields: []model.Field{
				{Name: "zed", Type: model.Primitive{Kind: model.String}},
				{Name: "alpha", Type: model.Primitive{Kind: model.String}},
			}},
			expectedDoc: "",
		},
		{
			name:        "nullable list, null last",
			schema:      `{type: object, properties: {a: {type: [string, "null"]}}}`,
			expected:    model.Object{Fields: []model.Field{{Name: "a", Type: model.Primitive{Kind: model.String}, Nullable: true}}},
			expectedDoc: "",
		},
		{
			name:        "nullable list, null first",
			schema:      `{type: object, properties: {a: {type: ["null", string]}}}`,
			expected:    model.Object{Fields: []model.Field{{Name: "a", Type: model.Primitive{Kind: model.String}, Nullable: true}}},
			expectedDoc: "",
		},
		{
			name:        "field ref with description",
			schema:      `{type: object, properties: {a: {$ref: ` + addressRef + `, description: d}}}`,
			expected:    model.Object{Fields: []model.Field{{Name: "a", Doc: "d", Type: model.Ref{Name: "Address"}}}},
			expectedDoc: "",
		},
		{
			name:        "nullable ref, null last",
			schema:      `{type: object, properties: {a: {oneOf: [{$ref: ` + addressRef + `}, {type: "null"}]}}}`,
			expected:    model.Object{Fields: []model.Field{{Name: "a", Type: model.Ref{Name: "Address"}, Nullable: true}}},
			expectedDoc: "",
		},
		{
			name:        "nullable ref, null first",
			schema:      `{type: object, properties: {a: {oneOf: [{type: "null"}, {$ref: ` + addressRef + `}]}}}`,
			expected:    model.Object{Fields: []model.Field{{Name: "a", Type: model.Ref{Name: "Address"}, Nullable: true}}},
			expectedDoc: "",
		},
		{
			name:        "literal field",
			schema:      `{type: object, properties: {kind: {type: string, const: circle}}}`,
			expected:    model.Object{Fields: []model.Field{{Name: "kind", Type: model.Literal{Value: "circle"}}}},
			expectedDoc: "",
		},
		{
			name:   "union without mapping",
			schema: `{oneOf: [{$ref: ` + circleRef + `}, {$ref: ` + squareRef + `}], discriminator: {propertyName: kind}}`,
			expected: model.Union{
				Discriminator: "kind",
				Variants:      []model.Ref{{Name: "Circle"}, {Name: "Square"}},
			},
			expectedDoc: "",
		},
		{
			name: "union with mapping",
			schema: `{oneOf: [{$ref: ` + circleRef + `}, {$ref: ` + squareRef + `}], description: d, ` +
				`discriminator: {propertyName: kind, mapping: {circle: ` + circleRef + `, square: ` + squareRef + `}}}`,
			expected: model.Union{
				Discriminator: "kind",
				Variants:      []model.Ref{{Name: "Circle"}, {Name: "Square"}},
				Mapping:       map[string]string{"circle": "Circle", "square": "Square"},
			},
			expectedDoc: "d",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			spec, diagnostics := read(t, schemaDoc(test.schema))
			if len(diagnostics) != 0 {
				t.Fatalf("diagnostics = %v, expected none", diagnostics)
			}
			decl, ok := spec.Lookup("T")
			if !ok {
				t.Fatal("declaration T not found")
			}
			if got := clearPositions(decl.Type); !reflect.DeepEqual(got, test.expected) {
				t.Errorf("Type = %#v, expected %#v", got, test.expected)
			}
			if decl.Doc != test.expectedDoc {
				t.Errorf("Doc = %q, expected %q", decl.Doc, test.expectedDoc)
			}
		})
	}
}

func TestReadRecordsCompositePositions(t *testing.T) {
	source := schemaDoc(`{type: object, properties: {a: {$ref: '#/components/schemas/B'}}}`)
	spec, diagnostics := read(t, source)
	if len(diagnostics) != 0 {
		t.Fatalf("diagnostics = %v, expected none", diagnostics)
	}
	decl, _ := spec.Lookup("T")
	fieldNode := decl.Type.(model.Object).Fields[0]

	fieldLine, fieldCol := locate(t, source, "a:", 0)
	refLine, refCol := locate(t, source, "'#/components", 0)
	if expected := (model.Pos{Line: fieldLine, Col: fieldCol}); fieldNode.Pos != expected {
		t.Errorf("Field.Pos = %v, expected %v", fieldNode.Pos, expected)
	}
	if expected := (model.Pos{Line: refLine, Col: refCol}); fieldNode.Type.(model.Ref).Pos != expected {
		t.Errorf("Ref.Pos = %v, expected %v", fieldNode.Type.(model.Ref).Pos, expected)
	}
}

func TestReadRecordsArrayAndUnionPositions(t *testing.T) {
	source := schemasHeader +
		"    Items: {type: array, items: {type: string}}\n" +
		"    Shape: {oneOf: [{$ref: '#/components/schemas/Items'}, {$ref: '#/components/schemas/Items'}], discriminator: {propertyName: k}}\n"
	spec, _ := read(t, source)

	items, _ := spec.Lookup("Items")
	itemsLine, itemsCol := locate(t, source, "{type: array", 0)
	if expected := (model.Pos{Line: itemsLine, Col: itemsCol}); items.Type.(model.Array).Pos != expected {
		t.Errorf("Array.Pos = %v, expected %v", items.Type.(model.Array).Pos, expected)
	}

	shape, _ := spec.Lookup("Shape")
	shapeLine, shapeCol := locate(t, source, "{oneOf", 0)
	if expected := (model.Pos{Line: shapeLine, Col: shapeCol}); shape.Type.(model.Union).Pos != expected {
		t.Errorf("Union.Pos = %v, expected %v", shape.Type.(model.Union).Pos, expected)
	}
}

func TestReadCompositeRefusals(t *testing.T) {
	const refB = `'#/components/schemas/B'`
	const refC = `'#/components/schemas/C'`
	const inlineAdvice = "is not supported; declare it under components/schemas and use $ref"
	const nullAdvice = "null is only allowed on an object field"

	tests := []struct {
		name     string
		schema   string
		marker   string
		skip     int
		expected string
	}{
		{name: "anyOf", schema: `{anyOf: [{type: string}]}`, marker: "anyOf", skip: 0, expected: "anyOf is not supported; use oneOf with a discriminator"},
		{name: "allOf", schema: `{allOf: [{type: string}]}`, marker: "allOf", skip: 0, expected: "allOf is not supported; write the properties out in one object"},
		{name: "not", schema: `{type: string, not: {}}`, marker: "not", skip: 0, expected: `"not" is not supported`},
		{name: "if", schema: `{type: string, if: {}}`, marker: "if:", skip: 0, expected: `"if" is not supported`},
		{name: "then", schema: `{type: string, then: {}}`, marker: "then", skip: 0, expected: `"then" is not supported`},
		{name: "else", schema: `{type: string, else: {}}`, marker: "else", skip: 0, expected: `"else" is not supported`},
		{
			name: "inline object in a field", schema: `{type: object, properties: {a: {type: object, properties: {b: {type: string}}}}}`,
			marker: "object", skip: 1, expected: "inline object " + inlineAdvice,
		},
		{
			name: "inline object in an element", schema: `{type: array, items: {type: object, properties: {a: {type: string}}}}`,
			marker: "object", skip: 0, expected: "inline object " + inlineAdvice,
		},
		{
			name: "inline enum in a field", schema: `{type: object, properties: {a: {type: string, enum: [x]}}}`,
			marker: "enum", skip: 0, expected: "inline enum " + inlineAdvice,
		},
		{
			name: "inline enum in an element", schema: `{type: array, items: {type: string, enum: [x]}}`,
			marker: "enum", skip: 0, expected: "inline enum " + inlineAdvice,
		},
		{
			name:   "inline union in a field",
			schema: `{type: object, properties: {a: {oneOf: [{$ref: ` + refB + `}, {$ref: ` + refC + `}], discriminator: {propertyName: k}}}}`,
			marker: "oneOf", skip: 0, expected: "inline union " + inlineAdvice,
		},
		{
			name: "const in a map value", schema: `{type: object, additionalProperties: {type: string, const: a}}`,
			marker: "const", skip: 0, expected: "const is only supported on an object field",
		},
		{
			name: "nullable type in a map value", schema: `{type: object, additionalProperties: {type: [string, "null"]}}`,
			marker: "[string", skip: 0, expected: nullAdvice,
		},
		{
			name: "inline object in a map value", schema: `{type: object, additionalProperties: {type: object, properties: {a: {type: string}}}}`,
			marker: "object", skip: 1, expected: "inline object " + inlineAdvice,
		},
		{
			name: "inline enum in a map value", schema: `{type: object, additionalProperties: {type: string, enum: [x]}}`,
			marker: "enum", skip: 0, expected: "inline enum " + inlineAdvice,
		},
		{
			name:   "inline union in an element",
			schema: `{type: array, items: {oneOf: [{$ref: ` + refB + `}, {$ref: ` + refC + `}], discriminator: {propertyName: k}}}`,
			marker: "oneOf", skip: 0, expected: "inline union " + inlineAdvice,
		},
		{
			name: "ref as a declaration", schema: `{$ref: ` + refB + `}`, marker: "$ref", skip: 0,
			expected: `a schema cannot be only a $ref; reference "B" directly where it is used`,
		},
		{name: "const on a declaration", schema: `{type: string, const: a}`, marker: "const", skip: 0, expected: "const is only supported on an object field"},
		{name: "const on an element", schema: `{type: array, items: {type: string, const: a}}`, marker: "const", skip: 0, expected: "const is only supported on an object field"},
		{
			name: "const beside format", schema: `{type: object, properties: {a: {type: string, const: a, format: uuid}}}`,
			marker: "format", skip: 0, expected: `"format" is not allowed beside const`,
		},
		{
			name: "const not a string", schema: `{type: object, properties: {a: {type: string, const: 5}}}`,
			marker: "5", skip: 0, expected: `"const" must be a string`,
		},
		{
			name: "const on an integer", schema: `{type: object, properties: {a: {type: integer, format: int32, const: 5}}}`,
			marker: "const", skip: 0, expected: `"const" is not allowed on an integer`,
		},
		{
			name: "ref to another file", schema: `{type: object, properties: {a: {$ref: './other.yaml#/Foo'}}}`,
			marker: `'./other.yaml#/Foo'`, skip: 0,
			expected: `$ref must be "#/components/schemas/<Name>"; other files and paths are not supported`,
		},
		{
			name: "ref to a path", schema: `{type: object, properties: {a: {$ref: '#/components/parameters/B'}}}`,
			marker: `'#/components/parameters/B'`, skip: 0,
			expected: `$ref must be "#/components/schemas/<Name>"; other files and paths are not supported`,
		},
		{
			name: "ref that is not a string", schema: `{type: object, properties: {a: {$ref: [x]}}}`,
			marker: "[x]", skip: 0,
			expected: `$ref must be "#/components/schemas/<Name>"; other files and paths are not supported`,
		},
		{
			name: "key beside ref", schema: `{type: object, properties: {a: {$ref: ` + refB + `, minLength: 1}}}`,
			marker: "minLength", skip: 0, expected: `"minLength" is not allowed beside $ref`,
		},
		{
			name: "two types in a list", schema: `{type: object, properties: {a: {type: [string, integer]}}}`,
			marker: "[string", skip: 0, expected: `type list must be exactly [T, "null"]`,
		},
		{
			name: "one type in a list", schema: `{type: object, properties: {a: {type: [string]}}}`,
			marker: "[string", skip: 0, expected: `type list must be exactly [T, "null"]`,
		},
		{
			name: "three types in a list", schema: `{type: object, properties: {a: {type: [string, integer, "null"]}}}`,
			marker: "[string", skip: 0, expected: `type list must be exactly [T, "null"]`,
		},
		{name: "null twice in a list", schema: `{type: object, properties: {a: {type: ["null", "null"]}}}`, marker: `["null"`, skip: 0, expected: `type list must be exactly [T, "null"]`},
		{name: "nullable type on a declaration", schema: `{type: [string, "null"]}`, marker: "[string", skip: 0, expected: nullAdvice},
		{name: "nullable type on an element", schema: `{type: array, items: {type: [string, "null"]}}`, marker: "[string", skip: 0, expected: nullAdvice},
		{
			name: "nullable ref on an element", schema: `{type: array, items: {oneOf: [{$ref: ` + refB + `}, {type: "null"}]}}`,
			marker: "oneOf", skip: 0, expected: nullAdvice,
		},
		{
			name: "nullable ref on a declaration", schema: `{oneOf: [{$ref: ` + refB + `}, {type: "null"}]}`,
			marker: "oneOf", skip: 0, expected: nullAdvice,
		},
		{name: "oneOf without a discriminator", schema: `{oneOf: [{$ref: ` + refB + `}, {$ref: ` + refC + `}]}`, marker: "oneOf", skip: 0, expected: "oneOf needs a discriminator with a propertyName"},
		{
			name:   "discriminator without a propertyName",
			schema: `{oneOf: [{$ref: ` + refB + `}, {$ref: ` + refC + `}], discriminator: {mapping: {}}}`,
			marker: "{mapping", skip: 0, expected: "oneOf needs a discriminator with a propertyName",
		},
		{
			name:   "oneOf entry that is not a ref",
			schema: `{oneOf: [{$ref: ` + refB + `}, {type: string}], discriminator: {propertyName: k}}`,
			marker: "{type: string}", skip: 0, expected: "oneOf entries must each be a $ref",
		},
		{
			name:   "oneOf entry with a sibling key",
			schema: `{oneOf: [{$ref: ` + refB + `, description: d}, {$ref: ` + refC + `}], discriminator: {propertyName: k}}`,
			marker: "{$ref: " + refB, skip: 0, expected: "oneOf entries must each be a $ref",
		},
		{
			name: "oneOf with one entry", schema: `{oneOf: [{$ref: ` + refB + `}], discriminator: {propertyName: k}}`,
			marker: "[{$ref", skip: 0, expected: "oneOf needs at least two entries",
		},
		{name: "oneOf that is not a list", schema: `{oneOf: x}`, marker: "x", skip: 0, expected: "oneOf must be a list of schemas"},
		{
			name:   "key beside oneOf",
			schema: `{oneOf: [{$ref: ` + refB + `}, {$ref: ` + refC + `}], discriminator: {propertyName: k}, type: string}`,
			marker: "type", skip: 0, expected: `"type" is not allowed beside oneOf`,
		},
		{
			name:   "mapping value that is not a schema ref",
			schema: `{oneOf: [{$ref: ` + refB + `}, {$ref: ` + refC + `}], discriminator: {propertyName: k, mapping: {b: Bee}}}`,
			marker: "Bee", skip: 0, expected: `$ref must be "#/components/schemas/<Name>"; other files and paths are not supported`,
		},
		{
			name: "duplicate property", schema: `{type: object, properties: {a: {type: string}, a: {type: string}}}`,
			marker: "a:", skip: 1, expected: `duplicate key "a"`,
		},
		{
			name:   "duplicate mapping tag",
			schema: `{oneOf: [{$ref: ` + refB + `}, {$ref: ` + refC + `}], discriminator: {propertyName: k, mapping: {b: ` + refB + `, b: ` + refC + `}}}`,
			marker: "b:", skip: 1, expected: `duplicate key "b"`,
		},
		{
			name: "properties and additionalProperties", schema: `{type: object, properties: {}, additionalProperties: {type: string}}`,
			marker: "additionalProperties", skip: 0, expected: "additionalProperties is not supported on an object with properties",
		},
		{name: "additionalProperties true", schema: `{type: object, additionalProperties: true}`, marker: "true", skip: 0, expected: "additionalProperties must be a schema"},
		{name: "additionalProperties false", schema: `{type: object, additionalProperties: false}`, marker: "false", skip: 0, expected: "additionalProperties must be a schema"},
		{name: "object with neither", schema: `{type: object}`, marker: "object", skip: 0, expected: `object needs "properties" or "additionalProperties"`},
		{
			name: "required names a missing property", schema: `{type: object, properties: {a: {type: string}}, required: [b]}`,
			marker: "b]", skip: 0, expected: `required property "b" is not declared in properties`,
		},
		{
			name: "required lists a name twice", schema: `{type: object, properties: {a: {type: string}}, required: [a, a]}`,
			marker: "a]", skip: 0, expected: `required lists "a" twice`,
		},
		{
			name: "required is not a list", schema: `{type: object, properties: {a: {type: string}}, required: a}`,
			marker: "a}", skip: 0, expected: `"required" must be a list of property names`,
		},
		{
			name: "properties is not a mapping", schema: `{type: object, properties: [a]}`,
			marker: "[a]", skip: 0, expected: `"properties" must be a mapping`,
		},
		{
			name: "properties not a mapping beside required", schema: `{type: object, properties: [a], required: [a]}`,
			marker: "[a]", skip: 0, expected: `"properties" must be a mapping`,
		},
		{
			name: "capitalised property", schema: `{type: object, properties: {Email: {type: string}}}`,
			marker: "Email", skip: 0, expected: `property name "Email" must start with a lowercase letter and use only letters, digits, and underscores`,
		},
		{
			name: "underscore property", schema: `{type: object, properties: {_id: {type: string}}}`,
			marker: "_id", skip: 0, expected: `property name "_id" must start with a lowercase letter and use only letters, digits, and underscores`,
		},
		{name: "array without items", schema: `{type: array}`, marker: "array", skip: 0, expected: `array needs "items"`},
		{name: "array items not a mapping", schema: `{type: array, items: x}`, marker: "x", skip: 0, expected: "schema must be a mapping"},
		{name: "empty enum", schema: `{type: string, enum: []}`, marker: "[]", skip: 0, expected: "enum needs at least one value"},
		{name: "enum that is not a list", schema: `{type: string, enum: x}`, marker: "x", skip: 0, expected: `"enum" must be a list`},
		{
			name: "enum value with spaces", schema: `{type: string, enum: ["two words"]}`,
			marker: `"two words"`, skip: 0,
			expected: `enum value "two words" must be a string of letters, digits, hyphens, and underscores, starting with a letter`,
		},
		{
			name: "enum value that is a number", schema: `{type: string, enum: [5]}`,
			marker: "5", skip: 0, expected: `enum value 5 must be a string of letters, digits, hyphens, and underscores, starting with a letter`,
		},
		{
			name: "enum value that is a scalar with a control character", schema: `{type: string, enum: [!!int "\e"]}`,
			marker: "!!int", skip: 0, expected: `enum value "\x1b" must be a string of letters, digits, hyphens, and underscores, starting with a letter`,
		},
		{name: "format that is a list", schema: `{type: string, format: [uuid]}`, marker: "[uuid]", skip: 0, expected: `"format" must be a string`},
		{name: "format that is a mapping", schema: `{type: integer, format: {a: b}}`, marker: "{a: b}", skip: 0, expected: `"format" must be a string`},
		{name: "enum lists a value twice", schema: `{type: string, enum: [a, a]}`, marker: "a]", skip: 0, expected: `enum lists "a" twice`},
		{name: "enum beside another key", schema: `{type: string, enum: [a], minLength: 1}`, marker: "minLength", skip: 0, expected: `"minLength" is not allowed beside enum`},
		{name: "items on a string", schema: `{type: string, items: {type: string}}`, marker: "items", skip: 0, expected: `"items" is not allowed on a string`},
		{name: "enum on an integer", schema: `{type: integer, format: int32, enum: [a]}`, marker: "enum", skip: 0, expected: `"enum" is not allowed on an integer`},
		{name: "minimum on an array", schema: `{type: array, items: {type: string}, minimum: 1}`, marker: "minimum", skip: 0, expected: `"minimum" is not allowed on an array`},
		{name: "minLength on an object", schema: `{type: object, properties: {}, minLength: 1}`, marker: "minLength", skip: 0, expected: `"minLength" is not allowed on an object`},
		{name: "required on a map", schema: `{type: object, additionalProperties: {type: string}, required: [a]}`, marker: "required", skip: 0, expected: `"required" is not allowed on an object`},
		{
			name: "nullable", schema: `{type: string, nullable: true}`, marker: "nullable", skip: 0,
			expected: `nullable is OpenAPI 3.0; write type: [T, "null"] on an object field`,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			source := schemaDoc(test.schema)
			_, diagnostics := read(t, source)
			if len(diagnostics) != 1 {
				t.Fatalf("diagnostics = %v, expected exactly one", diagnostics)
			}
			line, col := locate(t, source, test.marker, test.skip)
			expected := diag.Diagnostic{File: "api.yaml", Line: line, Col: col, Message: test.expected}
			if diagnostics[0] != expected {
				t.Errorf("diagnostic = %v, expected %v", diagnostics[0], expected)
			}
		})
	}
}

func TestReadRefusedFieldKeepsTheDeclarationInvalid(t *testing.T) {
	source := schemasHeader + "    Bad: {type: object, properties: {a: {type: array}}}\n    Good: {type: boolean}\n"
	spec, diagnostics := read(t, source)
	if len(diagnostics) != 1 {
		t.Fatalf("diagnostics = %v, expected one", diagnostics)
	}
	bad, _ := spec.Lookup("Bad")
	if _, isInvalid := bad.Type.(model.Invalid); !isInvalid {
		t.Errorf("Bad = %#v, expected model.Invalid", bad.Type)
	}
	if _, ok := spec.Lookup("Good"); !ok {
		t.Error("declaration Good not found")
	}
}
