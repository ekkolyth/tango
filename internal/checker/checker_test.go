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
			name: "every kind",
			source: document(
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
			name:   "required const property outside a union",
			source: document(`Event: {type: object, required: [kind], properties: {kind: {type: string, const: ping}}}`),
		},
		{
			name: "required cycle broken by an optional field",
			source: document(
				`A: {type: object, required: [b], properties: {b: {$ref: `+ref("B")+`}}}`,
				`B: {type: object, properties: {a: {$ref: `+ref("A")+`}}}`,
			),
		},
		{
			name: "required cycle broken by a nullable field",
			source: document(
				`A: {type: object, required: [b], properties: {b: {$ref: `+ref("B")+`}}}`,
				`B: {type: object, required: [a], properties: {a: {oneOf: [{$ref: `+ref("A")+`}, {type: "null"}]}}}`,
			),
		},
		{
			name: "required cycle broken by an array",
			source: document(
				`A: {type: object, required: [b], properties: {b: {type: array, items: {$ref: `+ref("B")+`}}}}`,
				`B: {type: object, required: [a], properties: {a: {$ref: `+ref("A")+`}}}`,
			),
		},
		{
			name: "required cycle through a map",
			source: document(
				`A: {type: object, required: [bag], properties: {bag: {$ref: `+ref("Bag")+`}}}`,
				`Bag: {type: object, additionalProperties: {$ref: `+ref("A")+`}}`,
			),
		},
		{
			name: "required cycle through a union",
			source: document(
				`Circle: {type: object, required: [kind, inner], properties: {kind: {type: string, const: circle}, inner: {$ref: `+ref("Shape")+`}}}`,
				square,
				shape,
			),
		},
		{
			name: "array of objects that refer back",
			source: document(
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
			name:   "undeclared ref",
			source: document(`Holder: {type: object, properties: {a: {$ref: ` + ref("Missing") + `}}}`),
			marker: ref("Missing"), skip: 0, expected: `"Missing" is not declared under components/schemas`,
		},
		{
			name:   "undeclared union variant",
			source: document(circle, `Shape: {oneOf: [{$ref: `+ref("Circle")+`}, {$ref: `+ref("Missing")+`}], discriminator: {propertyName: kind}}`),
			marker: ref("Missing"), skip: 0, expected: `"Missing" is not declared under components/schemas`,
		},
		{
			name:   "variant is not an object",
			source: document(circle, label, `Shape: {oneOf: [{$ref: `+ref("Circle")+`}, {$ref: `+ref("Label")+`}], discriminator: {propertyName: kind}}`),
			marker: ref("Label"), skip: 0, expected: `union variant "Label" must be an object`,
		},
		{
			name: "variant without the discriminator property",
			source: document(
				circle,
				`Square: {type: object, properties: {side: {type: number, format: double}}}`,
				shape,
			),
			marker: ref("Square"), skip: 0, expected: `union variant "Square" needs a "kind" property with a const`,
		},
		{
			name: "discriminator property is not a const",
			source: document(
				circle,
				`Square: {type: object, required: [kind], properties: {kind: {type: string}}}`,
				shape,
			),
			marker: `kind: {type: string}}`, skip: 0, expected: `discriminator property "kind" must be a required, non-null const`,
		},
		{
			name: "discriminator property is optional",
			source: document(
				circle,
				`Square: {type: object, properties: {kind: {type: string, const: square}}}`,
				shape,
			),
			marker: `kind: {type: string, const: square}`, skip: 0, expected: `discriminator property "kind" must be a required, non-null const`,
		},
		{
			name: "discriminator property is nullable",
			source: document(
				circle,
				`Square: {type: object, required: [kind], properties: {kind: {type: [string, "null"], const: square}}}`,
				shape,
			),
			marker: `kind: {type: [string`, skip: 0, expected: `discriminator property "kind" must be a required, non-null const`,
		},
		{
			name:   "const property is optional",
			source: document(`Event: {type: object, properties: {kind: {type: string, const: ping}}}`),
			marker: `kind: {type: string, const: ping}`, skip: 0, expected: `const property "kind" must be required and non-null`,
		},
		{
			name:   "const property is nullable",
			source: document(`Event: {type: object, required: [kind], properties: {kind: {type: [string, "null"], const: ping}}}`),
			marker: `kind: {type: [string`, skip: 0, expected: `const property "kind" must be required and non-null`,
		},
		{
			name: "two variants share a tag",
			source: document(
				circle,
				`Square: {type: object, required: [kind], properties: {kind: {type: string, const: circle}}}`,
				shape,
			),
			marker: ref("Square"), skip: 0, expected: `union tag "circle" is used by both "Circle" and "Square"`,
		},
		{
			name: "mapping disagrees with the tags",
			source: document(
				circle,
				square,
				`Shape: {oneOf: [{$ref: `+ref("Circle")+`}, {$ref: `+ref("Square")+`}], `+
					`discriminator: {propertyName: kind, mapping: {circle: `+ref("Circle")+`, round: `+ref("Square")+`}}}`,
			),
			marker: `{oneOf: [`, skip: 0, expected: `discriminator mapping must list exactly the variants' const values`,
		},
		{
			name: "mapping leaves out a variant",
			source: document(
				circle,
				square,
				`Shape: {oneOf: [{$ref: `+ref("Circle")+`}, {$ref: `+ref("Square")+`}], `+
					`discriminator: {propertyName: kind, mapping: {circle: `+ref("Circle")+`}}}`,
			),
			marker: `{oneOf: [`, skip: 0, expected: `discriminator mapping must list exactly the variants' const values`,
		},
		{
			name:   "properties that become the same Go field",
			source: document(`U: {type: object, properties: {userId: {type: string}, user_id: {type: string}}}`),
			marker: `user_id`, skip: 0, expected: `properties "userId" and "user_id" both become the Go field "UserID"`,
		},
		{
			name:   "property named validate",
			source: document(`U: {type: object, properties: {validate: {type: string}}}`),
			marker: `validate`, skip: 0, expected: `property "validate" collides with the generated Go method "Validate"`,
		},
		{
			name:   "property named marshalJSON",
			source: document(`U: {type: object, properties: {marshalJSON: {type: string}}}`),
			marker: `marshalJSON`, skip: 0, expected: `property "marshalJSON" collides with the generated Go method "MarshalJSON"`,
		},
		{
			name:   "property named unmarshalJSON",
			source: document(`U: {type: object, properties: {unmarshalJSON: {type: string}}}`),
			marker: `unmarshalJSON`, skip: 0, expected: `property "unmarshalJSON" collides with the generated Go method "UnmarshalJSON"`,
		},
		{
			name:   "enum constant equals a schema name",
			source: document(`Status: {type: string, enum: [draft]}`, `StatusDraft: {type: string}`),
			marker: `StatusDraft:`, skip: 0, expected: `Go name "StatusDraft" is generated twice`,
		},
		{
			name:   "union decoder equals a schema name",
			source: document(circle, square, shape, `UnmarshalShape: {type: string}`),
			marker: `UnmarshalShape:`, skip: 0, expected: `Go name "UnmarshalShape" is generated twice`,
		},
		{
			name:   "schema named like another's input type",
			source: document(`User: {type: object, properties: {at: {type: string, format: date-time}}}`, `UserInput: {type: string}`),
			marker: `UserInput:`, skip: 0, expected: `TypeScript name "UserInput" is generated twice`,
		},
		{
			name:   "minLength above maxLength",
			source: document(`T: {type: string, minLength: 5, maxLength: 2}`),
			marker: `{type: string, minLength`, skip: 0, expected: `"minLength" is greater than "maxLength"`,
		},
		{
			name:   "minItems above maxItems",
			source: document(`T: {type: array, items: {type: string}, minItems: 3, maxItems: 1}`),
			marker: `{type: array`, skip: 0, expected: `"minItems" is greater than "maxItems"`,
		},
		{
			name:   "minimum above maximum",
			source: document(`T: {type: integer, format: int32, minimum: 9, maximum: 2}`),
			marker: `{type: integer`, skip: 0, expected: `"minimum" is greater than "maximum"`,
		},
		{
			name:   "fractional minimum on an integer",
			source: document(`T: {type: integer, format: int32, minimum: 1.5}`),
			marker: `{type: integer`, skip: 0, expected: `"minimum" must be a whole number on an integer`,
		},
		{
			name: "required properties containing each other",
			source: document(
				`A: {type: object, required: [b], properties: {b: {$ref: `+ref("B")+`}}}`,
				`B: {type: object, required: [a], properties: {a: {$ref: `+ref("A")+`}}}`,
			),
			marker: `A: {`, skip: 0, expected: `"A" contains itself through required properties; make one of them optional`,
		},
		{
			name:   "required property of its own type",
			source: document(`A: {type: object, required: [me], properties: {me: {$ref: ` + ref("A") + `}}}`),
			marker: `A: {`, skip: 0, expected: `"A" contains itself through required properties; make one of them optional`,
		},
		{
			name:   "int32 maximum out of range",
			source: document(`T: {type: integer, format: int32, maximum: 3000000000}`),
			marker: `{type: integer`, skip: 0, expected: `"maximum" is outside the range of int32`,
		},
		{
			name:   "int64 maximum out of range",
			source: document(`T: {type: integer, format: int64, maximum: 1e19}`),
			marker: `{type: integer`, skip: 0, expected: `"maximum" is outside the range of int64`,
		},
		{
			name:   "int64 minimum beyond the safe integers",
			source: document(`T: {type: integer, format: int64, minimum: -9007199254740992}`),
			marker: `{type: integer`, skip: 0, expected: `"minimum" is outside the range of int64`,
		},
		{
			name:   "fractional maximum out of range reports once",
			source: document(`T: {type: integer, format: int32, maximum: 3000000000.5}`),
			marker: `{type: integer`, skip: 0, expected: `"maximum" must be a whole number on an integer`,
		},
		{
			name:   "fractional minimum that rounds to a whole number at 256 bits",
			source: document(`T: {type: integer, format: int32, minimum: 1.` + strings.Repeat("0", 78) + `1}`),
			marker: `{type: integer`, skip: 0, expected: `"minimum" must be a whole number on an integer`,
		},
		{
			name:   "int32 minimum out of range",
			source: document(`T: {type: integer, format: int32, minimum: -2147483649}`),
			marker: `{type: integer`, skip: 0, expected: `"minimum" is outside the range of int32`,
		},
		{
			name:   "int32 exclusiveMinimum out of range",
			source: document(`T: {type: integer, format: int32, exclusiveMinimum: -2147483649}`),
			marker: `{type: integer`, skip: 0, expected: `"exclusiveMinimum" is outside the range of int32`,
		},
		{
			name:   "int32 exclusiveMaximum out of range",
			source: document(`T: {type: integer, format: int32, exclusiveMaximum: 3000000000}`),
			marker: `{type: integer`, skip: 0, expected: `"exclusiveMaximum" is outside the range of int32`,
		},
		{
			name:   "array of itself",
			source: document(`A: {type: array, items: {$ref: ` + ref("A") + `}}`),
			marker: `A: {`, skip: 0, expected: `"A" refers to itself without passing through an object`,
		},
		{
			name: "map and array that refer to each other",
			source: document(
				`A: {type: object, additionalProperties: {$ref: `+ref("B")+`}}`,
				`B: {type: array, items: {$ref: `+ref("A")+`}}`,
			),
			marker: `A: {`, skip: 0, expected: `"A" refers to itself without passing through an object`,
		},
		{
			name:   "pattern with lookaround",
			source: document(`T: {type: string, pattern: '(?=x)'}`),
			marker: `'(?=x)'`, skip: 0, expected: `pattern uses lookaround, which is not supported`,
		},
		{
			name:   "required property named constructor",
			source: document(`Holder: {type: object, required: [constructor], properties: {constructor: {type: string}}}`),
			marker: "constructor: {", skip: 0, expected: `property name "constructor" is a built-in JavaScript object member; choose another name`,
		},
		{
			name:   "pattern with an invalid escape",
			source: document(`Outer: {type: object, properties: {code: {type: string, pattern: '\_'}}}`),
			marker: `'\_'`, skip: 0, expected: `pattern uses an unsupported escape, which is not supported`,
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

func TestCheckRefusesBuiltInMemberNames(t *testing.T) {
	names := []string{"constructor", "toString", "toLocaleString", "valueOf", "hasOwnProperty", "isPrototypeOf", "propertyIsEnumerable"}
	for _, name := range names {
		t.Run(name, func(t *testing.T) {
			source := document(`Holder: {type: object, properties: {` + name + `: {type: string}}}`)
			got := check(t, source)
			line, col := locate(t, source, name, 0)
			expected := diag.Diagnostic{
				File: "api.yaml", Line: line, Col: col,
				Message: `property name "` + name + `" is a built-in JavaScript object member; choose another name`,
			}
			if len(got) != 1 || got[0] != expected {
				t.Errorf("Check = %v, expected [%v]", got, expected)
			}
		})
	}
}

func TestCheckAcceptsNamesThatOnlyContainBuiltInMembers(t *testing.T) {
	source := document(`Holder: {type: object, properties: {toStringValue: {type: string}, constructorId: {type: string}}}`)
	if got := check(t, source); len(got) != 0 {
		t.Errorf("Check = %v, expected none", got)
	}
}

func TestCheckSkipsInvalid(t *testing.T) {
	spec := &model.Spec{Decls: []model.Decl{
		{Name: "Broken", Type: model.Invalid{}},
		{Name: "Holder", Type: model.Object{Fields: []model.Field{
			{Name: "a", Type: model.Ref{Name: "Broken"}, Required: true},
			{Name: "b", Type: model.Invalid{}, Required: true},
		}}},
		{Name: "Circle", Type: model.Object{Fields: []model.Field{{Name: "kind", Type: model.Invalid{}, Required: true}}}},
		{Name: "Shape", Type: model.Union{Discriminator: "kind", Variants: []model.Ref{{Name: "Broken"}, {Name: "Circle"}}}},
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
