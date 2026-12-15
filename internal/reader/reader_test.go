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
		{"enum", `{type: string, enum: [draft, sent]}`, model.Enum{Values: []string{"draft", "sent"}}, ""},
		{
			"enum with description", `{type: string, enum: [a-b, c_d], description: d}`,
			model.Enum{Values: []string{"a-b", "c_d"}}, "d",
		},
		{
			"array with minItems",
			`{type: array, items: {type: string}, minItems: 1}`,
			model.Array{Elem: model.Primitive{Kind: model.String}, MinItems: ptr(1)},
			"",
		},
		{
			"array of refs",
			`{type: array, items: {$ref: ` + addressRef + `}, maxItems: 3, description: d}`,
			model.Array{Elem: model.Ref{Name: "Address"}, MaxItems: ptr(3)},
			"d",
		},
		{
			"array of arrays",
			`{type: array, items: {type: array, items: {type: boolean}}}`,
			model.Array{Elem: model.Array{Elem: model.Primitive{Kind: model.Boolean}}},
			"",
		},
		{
			"map",
			`{type: object, additionalProperties: {type: integer, format: int32}}`,
			model.Map{Value: model.Primitive{Kind: model.Int32}},
			"",
		},
		{
			"map of refs",
			`{type: object, additionalProperties: {$ref: ` + addressRef + `}}`,
			model.Map{Value: model.Ref{Name: "Address"}},
			"",
		},
		{
			"object with required",
			`{type: object, properties: {a: {type: string}, b: {type: boolean}}, required: [a]}`,
			model.Object{Fields: []model.Field{
				{Name: "a", Type: model.Primitive{Kind: model.String}, Required: true},
				{Name: "b", Type: model.Primitive{Kind: model.Boolean}},
			}},
			"",
		},
		{"object with no properties", `{type: object, properties: {}}`, model.Object{Fields: []model.Field{}}, ""},
		{
			"field order follows the spec",
			`{type: object, properties: {zed: {type: string}, alpha: {type: string}}}`,
			model.Object{Fields: []model.Field{
				{Name: "zed", Type: model.Primitive{Kind: model.String}},
				{Name: "alpha", Type: model.Primitive{Kind: model.String}},
			}},
			"",
		},
		{
			"nullable list, null last",
			`{type: object, properties: {a: {type: [string, "null"]}}}`,
			model.Object{Fields: []model.Field{{Name: "a", Type: model.Primitive{Kind: model.String}, Nullable: true}}},
			"",
		},
		{
			"nullable list, null first",
			`{type: object, properties: {a: {type: ["null", string]}}}`,
			model.Object{Fields: []model.Field{{Name: "a", Type: model.Primitive{Kind: model.String}, Nullable: true}}},
			"",
		},
		{
			"field ref with description",
			`{type: object, properties: {a: {$ref: ` + addressRef + `, description: d}}}`,
			model.Object{Fields: []model.Field{{Name: "a", Doc: "d", Type: model.Ref{Name: "Address"}}}},
			"",
		},
		{
			"nullable ref, null last",
			`{type: object, properties: {a: {oneOf: [{$ref: ` + addressRef + `}, {type: "null"}]}}}`,
			model.Object{Fields: []model.Field{{Name: "a", Type: model.Ref{Name: "Address"}, Nullable: true}}},
			"",
		},
		{
			"nullable ref, null first",
			`{type: object, properties: {a: {oneOf: [{type: "null"}, {$ref: ` + addressRef + `}]}}}`,
			model.Object{Fields: []model.Field{{Name: "a", Type: model.Ref{Name: "Address"}, Nullable: true}}},
			"",
		},
		{
			"literal field",
			`{type: object, properties: {kind: {type: string, const: circle}}}`,
			model.Object{Fields: []model.Field{{Name: "kind", Type: model.Literal{Value: "circle"}}}},
			"",
		},
		{
			"union without mapping",
			`{oneOf: [{$ref: ` + circleRef + `}, {$ref: ` + squareRef + `}], discriminator: {propertyName: kind}}`,
			model.Union{
				Discriminator: "kind",
				Variants:      []model.Ref{{Name: "Circle"}, {Name: "Square"}},
			},
			"",
		},
		{
			"union with mapping",
			`{oneOf: [{$ref: ` + circleRef + `}, {$ref: ` + squareRef + `}], description: d, ` +
				`discriminator: {propertyName: kind, mapping: {circle: ` + circleRef + `, square: ` + squareRef + `}}}`,
			model.Union{
				Discriminator: "kind",
				Variants:      []model.Ref{{Name: "Circle"}, {Name: "Square"}},
				Mapping:       map[string]string{"circle": "Circle", "square": "Square"},
			},
			"d",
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
		{"anyOf", `{anyOf: [{type: string}]}`, "anyOf", 0, "anyOf is not supported; use oneOf with a discriminator"},
		{"allOf", `{allOf: [{type: string}]}`, "allOf", 0, "allOf is not supported; write the properties out in one object"},
		{"not", `{type: string, not: {}}`, "not", 0, `"not" is not supported`},
		{"if", `{type: string, if: {}}`, "if:", 0, `"if" is not supported`},
		{"then", `{type: string, then: {}}`, "then", 0, `"then" is not supported`},
		{"else", `{type: string, else: {}}`, "else", 0, `"else" is not supported`},
		{
			"inline object in a field", `{type: object, properties: {a: {type: object, properties: {b: {type: string}}}}}`,
			"object", 1, "inline object " + inlineAdvice,
		},
		{
			"inline object in an element", `{type: array, items: {type: object, properties: {a: {type: string}}}}`,
			"object", 0, "inline object " + inlineAdvice,
		},
		{
			"inline enum in a field", `{type: object, properties: {a: {type: string, enum: [x]}}}`,
			"enum", 0, "inline enum " + inlineAdvice,
		},
		{
			"inline enum in an element", `{type: array, items: {type: string, enum: [x]}}`,
			"enum", 0, "inline enum " + inlineAdvice,
		},
		{
			"inline union in a field",
			`{type: object, properties: {a: {oneOf: [{$ref: ` + refB + `}, {$ref: ` + refC + `}], discriminator: {propertyName: k}}}}`,
			"oneOf", 0, "inline union " + inlineAdvice,
		},
		{
			"ref as a declaration", `{$ref: ` + refB + `}`, "$ref", 0,
			`a schema cannot be only a $ref; reference "B" directly where it is used`,
		},
		{"const on a declaration", `{type: string, const: a}`, "const", 0, "const is only supported on an object field"},
		{"const on an element", `{type: array, items: {type: string, const: a}}`, "const", 0, "const is only supported on an object field"},
		{
			"const beside format", `{type: object, properties: {a: {type: string, const: a, format: uuid}}}`,
			"format", 0, `"format" is not allowed beside const`,
		},
		{
			"const not a string", `{type: object, properties: {a: {type: string, const: 5}}}`,
			"5", 0, `"const" must be a string`,
		},
		{
			"const on an integer", `{type: object, properties: {a: {type: integer, format: int32, const: 5}}}`,
			"const", 0, `"const" is not allowed on a integer`,
		},
		{
			"ref to another file", `{type: object, properties: {a: {$ref: './other.yaml#/Foo'}}}`,
			`'./other.yaml#/Foo'`, 0,
			`$ref must be "#/components/schemas/<Name>"; other files and paths are not supported`,
		},
		{
			"ref to a path", `{type: object, properties: {a: {$ref: '#/components/parameters/B'}}}`,
			`'#/components/parameters/B'`, 0,
			`$ref must be "#/components/schemas/<Name>"; other files and paths are not supported`,
		},
		{
			"ref that is not a string", `{type: object, properties: {a: {$ref: [x]}}}`,
			"[x]", 0,
			`$ref must be "#/components/schemas/<Name>"; other files and paths are not supported`,
		},
		{
			"key beside ref", `{type: object, properties: {a: {$ref: ` + refB + `, minLength: 1}}}`,
			"minLength", 0, `"minLength" is not allowed beside $ref`,
		},
		{
			"two types in a list", `{type: object, properties: {a: {type: [string, integer]}}}`,
			"[string", 0, `type list must be exactly [T, "null"]`,
		},
		{
			"one type in a list", `{type: object, properties: {a: {type: [string]}}}`,
			"[string", 0, `type list must be exactly [T, "null"]`,
		},
		{
			"three types in a list", `{type: object, properties: {a: {type: [string, integer, "null"]}}}`,
			"[string", 0, `type list must be exactly [T, "null"]`,
		},
		{"null twice in a list", `{type: object, properties: {a: {type: ["null", "null"]}}}`, `["null"`, 0, `type list must be exactly [T, "null"]`},
		{"nullable type on a declaration", `{type: [string, "null"]}`, "[string", 0, nullAdvice},
		{"nullable type on an element", `{type: array, items: {type: [string, "null"]}}`, "[string", 0, nullAdvice},
		{
			"nullable ref on an element", `{type: array, items: {oneOf: [{$ref: ` + refB + `}, {type: "null"}]}}`,
			"oneOf", 0, nullAdvice,
		},
		{
			"nullable ref on a declaration", `{oneOf: [{$ref: ` + refB + `}, {type: "null"}]}`,
			"oneOf", 0, nullAdvice,
		},
		{"oneOf without a discriminator", `{oneOf: [{$ref: ` + refB + `}, {$ref: ` + refC + `}]}`, "oneOf", 0, "oneOf needs a discriminator with a propertyName"},
		{
			"discriminator without a propertyName",
			`{oneOf: [{$ref: ` + refB + `}, {$ref: ` + refC + `}], discriminator: {mapping: {}}}`,
			"{mapping", 0, "oneOf needs a discriminator with a propertyName",
		},
		{
			"oneOf entry that is not a ref",
			`{oneOf: [{$ref: ` + refB + `}, {type: string}], discriminator: {propertyName: k}}`,
			"{type: string}", 0, "oneOf entries must each be a $ref",
		},
		{
			"oneOf entry with a sibling key",
			`{oneOf: [{$ref: ` + refB + `, description: d}, {$ref: ` + refC + `}], discriminator: {propertyName: k}}`,
			"{$ref: " + refB, 0, "oneOf entries must each be a $ref",
		},
		{
			"oneOf with one entry", `{oneOf: [{$ref: ` + refB + `}], discriminator: {propertyName: k}}`,
			"[{$ref", 0, "oneOf needs at least two entries",
		},
		{"oneOf that is not a list", `{oneOf: x}`, "x", 0, "oneOf must be a list of schemas"},
		{
			"key beside oneOf",
			`{oneOf: [{$ref: ` + refB + `}, {$ref: ` + refC + `}], discriminator: {propertyName: k}, type: string}`,
			"type", 0, `"type" is not allowed beside oneOf`,
		},
		{
			"mapping value that is not a schema ref",
			`{oneOf: [{$ref: ` + refB + `}, {$ref: ` + refC + `}], discriminator: {propertyName: k, mapping: {b: Bee}}}`,
			"Bee", 0, `$ref must be "#/components/schemas/<Name>"; other files and paths are not supported`,
		},
		{
			"duplicate property", `{type: object, properties: {a: {type: string}, a: {type: string}}}`,
			"a:", 1, `duplicate key "a"`,
		},
		{
			"duplicate mapping tag",
			`{oneOf: [{$ref: ` + refB + `}, {$ref: ` + refC + `}], discriminator: {propertyName: k, mapping: {b: ` + refB + `, b: ` + refC + `}}}`,
			"b:", 1, `duplicate key "b"`,
		},
		{
			"properties and additionalProperties", `{type: object, properties: {}, additionalProperties: {type: string}}`,
			"additionalProperties", 0, "additionalProperties is not supported on an object with properties",
		},
		{"additionalProperties true", `{type: object, additionalProperties: true}`, "true", 0, "additionalProperties must be a schema"},
		{"additionalProperties false", `{type: object, additionalProperties: false}`, "false", 0, "additionalProperties must be a schema"},
		{"object with neither", `{type: object}`, "object", 0, `object needs "properties" or "additionalProperties"`},
		{
			"required names a missing property", `{type: object, properties: {a: {type: string}}, required: [b]}`,
			"b]", 0, `required property "b" is not declared in properties`,
		},
		{
			"required lists a name twice", `{type: object, properties: {a: {type: string}}, required: [a, a]}`,
			"a]", 0, `required lists "a" twice`,
		},
		{
			"required is not a list", `{type: object, properties: {a: {type: string}}, required: a}`,
			"a}", 0, `"required" must be a list of property names`,
		},
		{
			"properties is not a mapping", `{type: object, properties: [a]}`,
			"[a]", 0, `"properties" must be a mapping`,
		},
		{
			"capitalised property", `{type: object, properties: {Email: {type: string}}}`,
			"Email", 0, `property name "Email" must start with a lowercase letter and use only letters, digits, and underscores`,
		},
		{
			"underscore property", `{type: object, properties: {_id: {type: string}}}`,
			"_id", 0, `property name "_id" must start with a lowercase letter and use only letters, digits, and underscores`,
		},
		{"array without items", `{type: array}`, "array", 0, `array needs "items"`},
		{"array items not a mapping", `{type: array, items: x}`, "x", 0, "schema must be a mapping"},
		{"empty enum", `{type: string, enum: []}`, "[]", 0, "enum needs at least one value"},
		{"enum that is not a list", `{type: string, enum: x}`, "x", 0, `"enum" must be a list`},
		{
			"enum value with spaces", `{type: string, enum: ["two words"]}`,
			`"two words"`, 0,
			`enum value "two words" must be a string of letters, digits, hyphens, and underscores, starting with a letter`,
		},
		{
			"enum value that is a number", `{type: string, enum: [5]}`,
			"5", 0, `enum value 5 must be a string of letters, digits, hyphens, and underscores, starting with a letter`,
		},
		{"enum lists a value twice", `{type: string, enum: [a, a]}`, "a]", 0, `enum lists "a" twice`},
		{"enum beside another key", `{type: string, enum: [a], minLength: 1}`, "minLength", 0, `"minLength" is not allowed beside enum`},
		{"items on a string", `{type: string, items: {type: string}}`, "items", 0, `"items" is not allowed on a string`},
		{"enum on an integer", `{type: integer, format: int32, enum: [a]}`, "enum", 0, `"enum" is not allowed on a integer`},
		{"minimum on an array", `{type: array, items: {type: string}, minimum: 1}`, "minimum", 0, `"minimum" is not allowed on a array`},
		{"minLength on an object", `{type: object, properties: {}, minLength: 1}`, "minLength", 0, `"minLength" is not allowed on a object`},
		{"required on a map", `{type: object, additionalProperties: {type: string}, required: [a]}`, "required", 0, `"required" is not allowed on a object`},
		{
			"nullable", `{type: string, nullable: true}`, "nullable", 0,
			`nullable is OpenAPI 3.0; write type: [T, "null"] on an object field`,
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
