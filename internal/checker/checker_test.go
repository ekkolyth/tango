package checker

import (
	"strings"
	"testing"

	"github.com/ekkolyth/tango/internal/diag"
	"github.com/ekkolyth/tango/internal/model"
	"github.com/ekkolyth/tango/internal/reader"
)

const schemasHeader = "openapi: 3.1.0\ncomponents:\n  schemas:\n"

func ref(name string) string { return `'#/components/schemas/` + name + `'` }

func document(decls ...string) string {
	return schemasHeader + "    " + strings.Join(decls, "\n    ") + "\n"
}

func check(t *testing.T, source string) diag.List {
	t.Helper()
	spec, diagnostics := reader.Read("api.yaml", []byte(source))
	if len(diagnostics) != 0 {
		t.Fatalf("reader diagnostics = %v, expected none", diagnostics)
	}
	return Check("api.yaml", spec)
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
	return strings.Count(before, "\n") + 1, offset - strings.LastIndex(before, "\n")
}

const (
	circle = `Circle: {type: object, required: [kind], properties: {kind: {type: string, const: circle}, radius: {type: number, format: double}}}`
	square = `Square: {type: object, required: [kind], properties: {kind: {type: string, const: square}, side: {type: number, format: double}}}`
	shape  = `Shape: {oneOf: [{$ref: ` + `'#/components/schemas/Circle'` + `}, {$ref: ` + `'#/components/schemas/Square'` + `}], discriminator: {propertyName: kind}}`
)

func TestCheckAccepts(t *testing.T) {
	tests := []struct {
		name   string
		source string
	}{
		{
			"every kind",
			document(
				`Status: {type: string, enum: [draft, live]}`,
				`Id: {type: string, format: uuid}`,
				`Name: {type: string, minLength: 1, maxLength: 20, pattern: '^[a-z]+$'}`,
				`Count: {type: integer, format: int32, minimum: 0, maximum: 100}`,
				`Big: {type: integer, format: int64, minimum: -9007199254740991, maximum: 9007199254740991}`,
				`Score: {type: number, format: double, minimum: -1.5, maximum: 1e300}`,
				`Created: {type: string, format: date-time}`,
				`Day: {type: string, format: date}`,
				`Flag: {type: boolean}`,
				`Tags: {type: array, items: {type: string}, minItems: 1, maxItems: 5}`,
				`Labels: {type: object, additionalProperties: {type: string}}`,
				circle,
				square,
				`Shape: {oneOf: [{$ref: `+ref("Circle")+`}, {$ref: `+ref("Square")+`}], `+
					`discriminator: {propertyName: kind, mapping: {circle: `+ref("Circle")+`, square: `+ref("Square")+`}}}`,
				`Node: {type: object, properties: {next: {$ref: `+ref("Node")+`}, owner: {$ref: `+ref("Id")+`}}}`,
			),
		},
		{
			"required const property outside a union",
			document(`Event: {type: object, required: [kind], properties: {kind: {type: string, const: ping}}}`),
		},
		{
			"required cycle broken by an optional field",
			document(
				`A: {type: object, required: [b], properties: {b: {$ref: `+ref("B")+`}}}`,
				`B: {type: object, properties: {a: {$ref: `+ref("A")+`}}}`,
			),
		},
		{
			"required cycle broken by a nullable field",
			document(
				`A: {type: object, required: [b], properties: {b: {$ref: `+ref("B")+`}}}`,
				`B: {type: object, required: [a], properties: {a: {oneOf: [{$ref: `+ref("A")+`}, {type: "null"}]}}}`,
			),
		},
		{
			"required cycle broken by an array",
			document(
				`A: {type: object, required: [b], properties: {b: {type: array, items: {$ref: `+ref("B")+`}}}}`,
				`B: {type: object, required: [a], properties: {a: {$ref: `+ref("A")+`}}}`,
			),
		},
		{
			"array of objects that refer back",
			document(
				`Tree: {type: array, items: {$ref: `+ref("Leaf")+`}}`,
				`Leaf: {type: object, properties: {tree: {$ref: `+ref("Tree")+`}}}`,
			),
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := check(t, test.source); len(got) != 0 {
				t.Errorf("Check = %v, expected none", got)
			}
		})
	}
}

func TestCheckRefusals(t *testing.T) {
	label := `Label: {type: string}`
	tests := []struct {
		name     string
		source   string
		marker   string
		skip     int
		expected string
	}{
		{
			"undeclared ref",
			document(`Holder: {type: object, properties: {a: {$ref: ` + ref("Missing") + `}}}`),
			ref("Missing"), 0, `"Missing" is not declared under components/schemas`,
		},
		{
			"undeclared union variant",
			document(circle, `Shape: {oneOf: [{$ref: `+ref("Circle")+`}, {$ref: `+ref("Missing")+`}], discriminator: {propertyName: kind}}`),
			ref("Missing"), 0, `"Missing" is not declared under components/schemas`,
		},
		{
			"variant is not an object",
			document(circle, label, `Shape: {oneOf: [{$ref: `+ref("Circle")+`}, {$ref: `+ref("Label")+`}], discriminator: {propertyName: kind}}`),
			ref("Label"), 0, `union variant "Label" must be an object`,
		},
		{
			"variant without the discriminator property",
			document(
				circle,
				`Square: {type: object, properties: {side: {type: number, format: double}}}`,
				shape,
			),
			ref("Square"), 0, `union variant "Square" needs a "kind" property with a const`,
		},
		{
			"discriminator property is not a const",
			document(
				circle,
				`Square: {type: object, required: [kind], properties: {kind: {type: string}}}`,
				shape,
			),
			`kind: {type: string}}`, 0, `discriminator property "kind" must be a required, non-null const`,
		},
		{
			"discriminator property is optional",
			document(
				circle,
				`Square: {type: object, properties: {kind: {type: string, const: square}}}`,
				shape,
			),
			`kind: {type: string, const: square}`, 0, `discriminator property "kind" must be a required, non-null const`,
		},
		{
			"discriminator property is nullable",
			document(
				circle,
				`Square: {type: object, required: [kind], properties: {kind: {type: [string, "null"], const: square}}}`,
				shape,
			),
			`kind: {type: [string`, 0, `discriminator property "kind" must be a required, non-null const`,
		},
		{
			"const property is optional",
			document(`Event: {type: object, properties: {kind: {type: string, const: ping}}}`),
			`kind: {type: string, const: ping}`, 0, `const property "kind" must be required and non-null`,
		},
		{
			"const property is nullable",
			document(`Event: {type: object, required: [kind], properties: {kind: {type: [string, "null"], const: ping}}}`),
			`kind: {type: [string`, 0, `const property "kind" must be required and non-null`,
		},
		{
			"two variants share a tag",
			document(
				circle,
				`Square: {type: object, required: [kind], properties: {kind: {type: string, const: circle}}}`,
				shape,
			),
			ref("Square"), 0, `union tag "circle" is used by both "Circle" and "Square"`,
		},
		{
			"mapping disagrees with the tags",
			document(
				circle,
				square,
				`Shape: {oneOf: [{$ref: `+ref("Circle")+`}, {$ref: `+ref("Square")+`}], `+
					`discriminator: {propertyName: kind, mapping: {circle: `+ref("Circle")+`, round: `+ref("Square")+`}}}`,
			),
			`{oneOf: [`, 0, `discriminator mapping must list exactly the variants' const values`,
		},
		{
			"mapping leaves out a variant",
			document(
				circle,
				square,
				`Shape: {oneOf: [{$ref: `+ref("Circle")+`}, {$ref: `+ref("Square")+`}], `+
					`discriminator: {propertyName: kind, mapping: {circle: `+ref("Circle")+`}}}`,
			),
			`{oneOf: [`, 0, `discriminator mapping must list exactly the variants' const values`,
		},
		{
			"properties that become the same Go field",
			document(`U: {type: object, properties: {userId: {type: string}, user_id: {type: string}}}`),
			`user_id`, 0, `properties "userId" and "user_id" both become the Go field "UserID"`,
		},
		{
			"property named validate",
			document(`U: {type: object, properties: {validate: {type: string}}}`),
			`validate`, 0, `property "validate" collides with the generated Go method "Validate"`,
		},
		{
			"property named marshalJSON",
			document(`U: {type: object, properties: {marshalJSON: {type: string}}}`),
			`marshalJSON`, 0, `property "marshalJSON" collides with the generated Go method "MarshalJSON"`,
		},
		{
			"property named unmarshalJSON",
			document(`U: {type: object, properties: {unmarshalJSON: {type: string}}}`),
			`unmarshalJSON`, 0, `property "unmarshalJSON" collides with the generated Go method "UnmarshalJSON"`,
		},
		{
			"enum constant equals a schema name",
			document(`Status: {type: string, enum: [draft]}`, `StatusDraft: {type: string}`),
			`StatusDraft:`, 0, `Go name "StatusDraft" is generated twice`,
		},
		{
			"union decoder equals a schema name",
			document(circle, square, shape, `UnmarshalShape: {type: string}`),
			`UnmarshalShape:`, 0, `Go name "UnmarshalShape" is generated twice`,
		},
		{
			"schema named like another's input type",
			document(`User: {type: object, properties: {at: {type: string, format: date-time}}}`, `UserInput: {type: string}`),
			`UserInput:`, 0, `TypeScript name "UserInput" is generated twice`,
		},
		{
			"minLength above maxLength",
			document(`T: {type: string, minLength: 5, maxLength: 2}`),
			`{type: string, minLength`, 0, `"minLength" is greater than "maxLength"`,
		},
		{
			"minItems above maxItems",
			document(`T: {type: array, items: {type: string}, minItems: 3, maxItems: 1}`),
			`{type: array`, 0, `"minItems" is greater than "maxItems"`,
		},
		{
			"minimum above maximum",
			document(`T: {type: integer, format: int32, minimum: 9, maximum: 2}`),
			`{type: integer`, 0, `"minimum" is greater than "maximum"`,
		},
		{
			"fractional minimum on an integer",
			document(`T: {type: integer, format: int32, minimum: 1.5}`),
			`{type: integer`, 0, `"minimum" must be a whole number on an integer`,
		},
		{
			"required properties containing each other",
			document(
				`A: {type: object, required: [b], properties: {b: {$ref: `+ref("B")+`}}}`,
				`B: {type: object, required: [a], properties: {a: {$ref: `+ref("A")+`}}}`,
			),
			`A: {`, 0, `"A" contains itself through required properties; make one of them optional`,
		},
		{
			"required property of its own type",
			document(`A: {type: object, required: [me], properties: {me: {$ref: ` + ref("A") + `}}}`),
			`A: {`, 0, `"A" contains itself through required properties; make one of them optional`,
		},
		{
			"int32 maximum out of range",
			document(`T: {type: integer, format: int32, maximum: 3000000000}`),
			`{type: integer`, 0, `"maximum" is outside the range of int32`,
		},
		{
			"int64 maximum out of range",
			document(`T: {type: integer, format: int64, maximum: 1e19}`),
			`{type: integer`, 0, `"maximum" is outside the range of int64`,
		},
		{
			"int64 minimum beyond the safe integers",
			document(`T: {type: integer, format: int64, minimum: -9007199254740992}`),
			`{type: integer`, 0, `"minimum" is outside the range of int64`,
		},
		{
			"array of itself",
			document(`A: {type: array, items: {$ref: ` + ref("A") + `}}`),
			`A: {`, 0, `"A" refers to itself without passing through an object`,
		},
		{
			"map and array that refer to each other",
			document(
				`A: {type: object, additionalProperties: {$ref: `+ref("B")+`}}`,
				`B: {type: array, items: {$ref: `+ref("A")+`}}`,
			),
			`A: {`, 0, `"A" refers to itself without passing through an object`,
		},
		{
			"pattern with lookaround",
			document(`T: {type: string, pattern: '(?=x)'}`),
			`'(?=x)'`, 0, `pattern uses lookaround, which is not supported`,
		},
		{
			"pattern with an invalid escape",
			document(`Outer: {type: object, properties: {code: {type: string, pattern: '\_'}}}`),
			`'\_'`, 0, `pattern uses an unsupported escape, which is not supported`,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got := check(t, test.source)
			line, col := locate(t, test.source, test.marker, test.skip)
			expected := diag.Diagnostic{File: "api.yaml", Line: line, Col: col, Message: test.expected}
			if len(got) != 1 || got[0] != expected {
				t.Errorf("Check = %v, expected [%v]", got, expected)
			}
		})
	}
}

func TestCheckSkipsInvalid(t *testing.T) {
	spec := &model.Spec{Decls: []model.Decl{
		{Name: "Broken", Type: model.Invalid{}},
		{Name: "Holder", Type: model.Object{Fields: []model.Field{
			{Name: "a", Type: model.Ref{Name: "Broken"}, Required: true},
			{Name: "b", Type: model.Invalid{}, Required: true},
		}}},
		{Name: "Shape", Type: model.Union{Discriminator: "kind", Variants: []model.Ref{{Name: "Broken"}}}},
	}}

	if got := Check("api.yaml", spec); len(got) != 0 {
		t.Errorf("Check = %v, expected none", got)
	}
}

// the reader turns away a double literal that overflows, so the model is built by hand
func TestCheckDoubleOutOfRange(t *testing.T) {
	huge := model.Number("1e400")
	spec := &model.Spec{Decls: []model.Decl{{
		Name: "T",
		Type: model.Primitive{Kind: model.Float64, Minimum: &huge, Pos: model.Pos{Line: 4, Col: 7}},
	}}}

	got := Check("api.yaml", spec)
	expected := diag.Diagnostic{File: "api.yaml", Line: 4, Col: 7, Message: `"minimum" is outside the range of double`}
	if len(got) != 1 || got[0] != expected {
		t.Errorf("Check = %v, expected [%v]", got, expected)
	}
}
