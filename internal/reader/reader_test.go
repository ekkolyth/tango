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

// locate returns the 1-based line and column of the skip-th occurrence of marker.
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
	if primitive, ok := declType.(model.Primitive); ok {
		primitive.Pos = model.Pos{}
		primitive.PatternPos = model.Pos{}
		return primitive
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
		{"string", `{type: string}`, model.Primitive{Kind: model.String}, ""},
		{"string with description", `{type: string, description: d}`, model.Primitive{Kind: model.String}, "d"},
		{
			"string rules",
			`{type: string, minLength: 1, maxLength: 9, pattern: "^a"}`,
			model.Primitive{Kind: model.String, MinLength: ptr(1), MaxLength: ptr(9), Pattern: ptr("^a")},
			"",
		},
		{"date-time", `{type: string, format: date-time}`, model.Primitive{Kind: model.DateTime}, ""},
		{"date", `{type: string, format: date}`, model.Primitive{Kind: model.Date}, ""},
		{"uuid", `{type: string, format: uuid}`, model.Primitive{Kind: model.UUID}, ""},
		{"boolean", `{type: boolean}`, model.Primitive{Kind: model.Boolean}, ""},
		{"int32", `{type: integer, format: int32}`, model.Primitive{Kind: model.Int32}, ""},
		{"int64", `{type: integer, format: int64}`, model.Primitive{Kind: model.Int64}, ""},
		{"double", `{type: number, format: double}`, model.Primitive{Kind: model.Float64}, ""},
		{
			"integer bounds",
			`{type: integer, format: int32, minimum: 1, exclusiveMaximum: 10}`,
			model.Primitive{Kind: model.Int32, Minimum: ptr(model.Number("1")), ExclusiveMaximum: ptr(model.Number("10"))},
			"",
		},
		{
			"all four number bounds keep their spelling",
			`{type: number, format: double, minimum: -0.5, maximum: 1e3, exclusiveMinimum: -1, exclusiveMaximum: 2.50}`,
			model.Primitive{
				Kind:             model.Float64,
				Minimum:          ptr(model.Number("-0.5")),
				Maximum:          ptr(model.Number("1e3")),
				ExclusiveMinimum: ptr(model.Number("-1")),
				ExclusiveMaximum: ptr(model.Number("2.50")),
			},
			"",
		},
		{"zero length", `{type: string, minLength: 0}`, model.Primitive{Kind: model.String, MinLength: ptr(0)}, ""},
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
		{"scalar document", "just text\n", "just", 0, "spec must be a YAML mapping"},
		{"list document", "- a\n", "- a", 0, "spec must be a YAML mapping"},
		{
			"missing openapi", "components:\n  schemas: {}\n", "components", 0,
			`missing "openapi"; TanGo reads OpenAPI 3.1 only`,
		},
		{
			"openapi 3.0.3", "openapi: 3.0.3\ncomponents:\n  schemas: {}\n", "3.0.3", 0,
			"OpenAPI 3.0.3 is not supported; TanGo reads OpenAPI 3.1 only",
		},
		{
			"missing components", "openapi: 3.1.0\n", "openapi", 0,
			`missing "components.schemas"; there is nothing to generate`,
		},
		{
			"components without schemas", "openapi: 3.1.0\ncomponents: {}\n", "{}", 0,
			`missing "components.schemas"; there is nothing to generate`,
		},
		{
			"schemas not a mapping", "openapi: 3.1.0\ncomponents:\n  schemas: [a]\n", "[a]", 0,
			`missing "components.schemas"; there is nothing to generate`,
		},
		{
			"lowercase declaration name", schemasHeader + "    user: {type: string}\n", "user", 0,
			`schema name "user" must be PascalCase: a capital letter, then letters and digits`,
		},
		{
			"underscore declaration name", schemasHeader + "    My_Type: {type: string}\n", "My_Type", 0,
			`schema name "My_Type" must be PascalCase: a capital letter, then letters and digits`,
		},
		{"schema is a scalar", schemaDoc(`5`), "5", 0, "schema must be a mapping"},
		{"schema is a list", schemaDoc(`[a]`), "[a]", 0, "schema must be a mapping"},
		{
			"no type", schemaDoc(`{description: d}`), "{description", 0,
			`schema has no "type"; every schema must state one`,
		},
		{
			"integer without format", schemaDoc(`{type: integer}`), "integer", 0,
			`integer needs "format: int32" or "format: int64"`,
		},
		{"number without format", schemaDoc(`{type: number}`), "number", 0, `number needs "format: double"`},
		{
			"number float", schemaDoc(`{type: number, format: float}`), "float", 0,
			`number format "float" is not supported; use double`,
		},
		{
			"integer int16", schemaDoc(`{type: integer, format: int16}`), "int16", 0,
			`integer format "int16" is not supported; use int32 or int64`,
		},
		{
			"string email", schemaDoc(`{type: string, format: email}`), "email", 0,
			`string format "email" is not supported; use date-time, date, or uuid, or no format`,
		},
		{
			"minLength on a formatted string", schemaDoc(`{type: string, format: uuid, minLength: 1}`), "minLength", 0,
			`"minLength" only applies to a string with no format`,
		},
		{
			"pattern on a formatted string", schemaDoc(`{type: string, format: date, pattern: x}`), "pattern", 0,
			`"pattern" only applies to a string with no format`,
		},
		{"minimum on boolean", schemaDoc(`{type: boolean, minimum: 1}`), "minimum", 0, `"minimum" is not allowed on a boolean`},
		{"minimum on string", schemaDoc(`{type: string, minimum: 1}`), "minimum", 0, `"minimum" is not allowed on a string`},
		{
			"minLength on integer", schemaDoc(`{type: integer, format: int32, minLength: 1}`), "minLength", 0,
			`"minLength" is not allowed on a integer`,
		},
		{"negative minLength", schemaDoc(`{type: string, minLength: -1}`), "-1", 0, `"minLength" must be a non-negative integer`},
		{"fractional minLength", schemaDoc(`{type: string, minLength: 1.5}`), "1.5", 0, `"minLength" must be a non-negative integer`},
		{"quoted minLength", schemaDoc(`{type: string, minLength: "3"}`), `"3"`, 0, `"minLength" must be a non-negative integer`},
		{
			"overflowing maxLength", schemaDoc(`{type: string, maxLength: 99999999999999999999}`), "99999999999999999999", 0,
			`"maxLength" must be a non-negative integer`,
		},
		{"pattern not a string", schemaDoc(`{type: string, pattern: 5}`), "5", 0, `"pattern" must be a string`},
		{"description not a string", schemaDoc(`{type: string, description: [a]}`), "[a]", 0, `"description" must be a string`},
		{"word minimum", schemaDoc(`{type: integer, format: int32, minimum: abc}`), "abc", 0, `"minimum" must be a number`},
		{"quoted minimum", schemaDoc(`{type: integer, format: int32, minimum: "5"}`), `"5"`, 0, `"minimum" must be a number`},
		{"infinite minimum", schemaDoc(`{type: number, format: double, minimum: .inf}`), ".inf", 0, `"minimum" must be a number`},
		{"hex minimum", schemaDoc(`{type: integer, format: int32, minimum: 0x1F}`), "0x1F", 0, `"minimum" must be a number`},
		{"underscored minimum", schemaDoc(`{type: integer, format: int32, minimum: 1_000}`), "1_000", 0, `"minimum" must be a number`},
		{"plus minimum", schemaDoc(`{type: integer, format: int32, minimum: +1}`), "+1", 0, `"minimum" must be a number`},
		{"bare fraction minimum", schemaDoc(`{type: number, format: double, minimum: .5}`), ".5", 0, `"minimum" must be a number`},
		{"leading zero maximum", schemaDoc(`{type: integer, format: int32, maximum: 01}`), "01", 0, `"maximum" must be a number`},
		{"duplicate key in schema", schemaDoc(`{type: string, type: string}`), "type", 1, `duplicate key "type"`},
		{
			"duplicate openapi key", "openapi: 3.1.0\nopenapi: 3.1.0\ncomponents:\n  schemas: {}\n", "openapi", 1,
			`duplicate key "openapi"`,
		},
		{
			"duplicate components key", "openapi: 3.1.0\ncomponents:\n  schemas: {}\n  schemas: {}\n", "schemas", 1,
			`duplicate key "schemas"`,
		},
		{
			"duplicate declaration name", schemasHeader + "    T: {type: string}\n    T: {type: boolean}\n", "T:", 1,
			`duplicate key "T"`,
		},
		{
			"null type", schemaDoc(`{type: "null"}`), `"null"`, 0,
			`type "null" is not supported on its own; write [T, "null"] on an object field`,
		},
		{"title", schemaDoc(`{type: string, title: x}`), "title", 0, `"title" is not part of the TanGo dialect`},
		{
			"anchor", schemasHeader + "    A: &a {type: string}\n    B: {type: string}\n", "&a", 0,
			"YAML anchors and aliases are not supported",
		},
		{
			"alias", schemasHeader + "    A: {type: string, description: &d x}\n    B: {type: string, description: *d}\n", "&d", 0,
			"YAML anchors and aliases are not supported",
		},
		{"ref not yet supported", schemaDoc(`{$ref: '#/components/schemas/B'}`), "$ref", 0, `"$ref" is not part of the TanGo dialect`},
		{"oneOf not yet supported", schemaDoc(`{oneOf: []}`), "oneOf", 0, `"oneOf" is not part of the TanGo dialect`},
		{"enum not yet supported", schemaDoc(`{type: string, enum: [a]}`), "enum", 0, `"enum" is not part of the TanGo dialect`},
		{"array not yet supported", schemaDoc(`{type: array}`), "array", 0, `type "array" is not part of the TanGo dialect`},
		{"object not yet supported", schemaDoc(`{type: object}`), "object", 0, `type "object" is not part of the TanGo dialect`},
		{"type list not yet supported", schemaDoc(`{type: [string, "null"]}`), "[string", 0, `"type" is not part of the TanGo dialect`},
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
