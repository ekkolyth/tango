package agreement

import (
	"bytes"
	"encoding/json"
	"math/big"
	"testing"
	"time"

	"github.com/ekkolyth/tango/internal/model"
)

func TestEquivalent(t *testing.T) {
	spec := &model.Spec{Decls: []model.Decl{{
		Name: "User",
		Type: model.Object{Fields: []model.Field{
			{Name: "name", Type: model.Primitive{Kind: model.String}, Required: true},
			{Name: "nickname", Type: model.Primitive{Kind: model.String}, Nullable: true},
		}},
	}}}
	number := func(kind model.PrimitiveKind) model.Type { return model.Primitive{Kind: kind} }
	tests := []struct {
		name     string
		typ      model.Type
		a, b     string
		expected bool
	}{
		{name: "int and float spelling", typ: number(model.Int64), a: `1`, b: `1.0`, expected: true},
		{name: "exponent spelling", typ: number(model.Float64), a: `1e2`, b: `100`, expected: true},
		{name: "spelling beyond float64 precision", typ: number(model.Int64), a: `1.0000000000000001`, b: `1`, expected: true},
		{name: "different numbers", typ: number(model.Int64), a: `1`, b: `2`, expected: false},
		{name: "same instant, different offsets", typ: number(model.DateTime), a: `"2024-01-15T12:30:00+02:00"`, b: `"2024-01-15T10:30:00Z"`, expected: true},
		{name: "different instants", typ: number(model.DateTime), a: `"2024-01-15T12:30:00Z"`, b: `"2024-01-15T10:30:00Z"`, expected: false},
		{name: "strings", typ: number(model.String), a: `"a"`, b: `"b"`, expected: false},
		{name: "booleans", typ: number(model.Boolean), a: `true`, b: `true`, expected: true},
		{name: "literal", typ: model.Literal{Value: "x"}, a: `"x"`, b: `"y"`, expected: false},
		{name: "array length", typ: model.Array{Elem: number(model.Int32)}, a: `[1,2]`, b: `[1]`, expected: false},
		{name: "array elements", typ: model.Array{Elem: number(model.Int32)}, a: `[1,2]`, b: `[1,2.0]`, expected: true},
		{name: "map keys", typ: model.Map{Value: number(model.Int32)}, a: `{"a":1}`, b: `{"b":1}`, expected: false},
		{name: "map values", typ: model.Map{Value: number(model.Int32)}, a: `{"a":1,"b":2}`, b: `{"b":2.0,"a":1}`, expected: true},
		{name: "object with undeclared property", typ: model.Ref{Name: "User"}, a: `{"name":"a"}`, b: `{"name":"a","extra":1}`, expected: true},
		{name: "null versus absent", typ: model.Ref{Name: "User"}, a: `{"name":"a","nickname":null}`, b: `{"name":"a"}`, expected: false},
		{name: "both null", typ: model.Ref{Name: "User"}, a: `{"name":"a","nickname":null}`, b: `{"name":"a","nickname":null}`, expected: true},
		{name: "declared field differs", typ: model.Ref{Name: "User"}, a: `{"name":"a"}`, b: `{"name":"b"}`, expected: false},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got := equivalent(spec, test.typ, decodeUseNumber(t, test.a), decodeUseNumber(t, test.b))
			if got != test.expected {
				t.Errorf("equivalent(%s, %s) = %v, expected %v", test.a, test.b, got, test.expected)
			}
		})
	}
}

func TestEquivalentUnion(t *testing.T) {
	spec := &model.Spec{Decls: []model.Decl{
		{Name: "Circle", Type: model.Object{Fields: []model.Field{
			{Name: "kind", Type: model.Literal{Value: "circle"}, Required: true},
			{Name: "radius", Type: model.Primitive{Kind: model.Float64}, Required: true},
		}}},
		{Name: "Square", Type: model.Object{Fields: []model.Field{
			{Name: "kind", Type: model.Literal{Value: "square"}, Required: true},
			{Name: "side", Type: model.Primitive{Kind: model.Float64}, Required: true},
		}}},
		{Name: "Shape", Type: model.Union{Discriminator: "kind", Variants: []model.Ref{{Name: "Circle"}, {Name: "Square"}}}},
	}}
	shape := model.Ref{Name: "Shape"}
	tests := []struct {
		name     string
		a, b     string
		expected bool
	}{
		{name: "same variant", a: `{"kind":"circle","radius":2}`, b: `{"kind":"circle","radius":2.0}`, expected: true},
		{name: "different tags", a: `{"kind":"circle","radius":2}`, b: `{"kind":"square","side":2}`, expected: false},
		{name: "same tag, different value", a: `{"kind":"circle","radius":2}`, b: `{"kind":"circle","radius":3}`, expected: false},
		{name: "unknown tag", a: `{"kind":"nope"}`, b: `{"kind":"nope"}`, expected: false},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got := equivalent(spec, shape, decodeUseNumber(t, test.a), decodeUseNumber(t, test.b))
			if got != test.expected {
				t.Errorf("equivalent(%s, %s) = %v, expected %v", test.a, test.b, got, test.expected)
			}
		})
	}
}

func decodeUseNumber(t *testing.T, text any) any {
	t.Helper()
	var raw []byte
	switch typed := text.(type) {
	case string:
		raw = []byte(typed)
	case json.RawMessage:
		raw = typed
	default:
		t.Fatalf("cannot decode %T", text)
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	var value any
	if err := decoder.Decode(&value); err != nil {
		t.Fatalf("%s: %v", raw, err)
	}
	return value
}

// 53 bits of precision: the wire rules read every number as a 64-bit float
func sameNumber(a, b any) bool {
	left, leftOK := a.(json.Number)
	right, rightOK := b.(json.Number)
	if !leftOK || !rightOK {
		return false
	}
	leftValue, _, leftErr := big.ParseFloat(left.String(), 10, 53, big.ToNearestEven)
	rightValue, _, rightErr := big.ParseFloat(right.String(), 10, 53, big.ToNearestEven)
	return leftErr == nil && rightErr == nil && leftValue.Cmp(rightValue) == 0
}

func sameInstant(a, b any) bool {
	left, leftOK := a.(string)
	right, rightOK := b.(string)
	if !leftOK || !rightOK {
		return false
	}
	leftTime, leftErr := time.Parse(time.RFC3339Nano, left)
	rightTime, rightErr := time.Parse(time.RFC3339Nano, right)
	return leftErr == nil && rightErr == nil && leftTime.Equal(rightTime)
}

// equivalent reports whether a and b, decoded with UseNumber, are the same
// value of type t under the spec's wire rules
func equivalent(spec *model.Spec, t model.Type, a, b any) bool {
	switch typed := t.(type) {
	case model.Primitive:
		switch typed.Kind {
		case model.Int32, model.Int64, model.Float64:
			return sameNumber(a, b)
		case model.DateTime:
			return sameInstant(a, b)
		}
		return a == b
	case model.Literal, model.Enum:
		return a == b
	case model.Array:
		left, leftOK := a.([]any)
		right, rightOK := b.([]any)
		if !leftOK || !rightOK || len(left) != len(right) {
			return false
		}
		for index := range left {
			if !equivalent(spec, typed.Elem, left[index], right[index]) {
				return false
			}
		}
		return true
	case model.Map:
		left, leftOK := a.(map[string]any)
		right, rightOK := b.(map[string]any)
		if !leftOK || !rightOK || len(left) != len(right) {
			return false
		}
		for key, leftValue := range left {
			rightValue, found := right[key]
			if !found || !equivalent(spec, typed.Value, leftValue, rightValue) {
				return false
			}
		}
		return true
	case model.Object:
		left, leftOK := a.(map[string]any)
		right, rightOK := b.(map[string]any)
		if !leftOK || !rightOK {
			return false
		}
		for _, field := range typed.Fields {
			leftValue, inLeft := left[field.Name]
			rightValue, inRight := right[field.Name]
			if inLeft != inRight {
				return false
			}
			if !inLeft {
				continue
			}
			if leftValue == nil || rightValue == nil {
				if leftValue != nil || rightValue != nil {
					return false
				}
				continue
			}
			if !equivalent(spec, field.Type, leftValue, rightValue) {
				return false
			}
		}
		return true
	case model.Union:
		left, leftOK := a.(map[string]any)
		right, rightOK := b.(map[string]any)
		if !leftOK || !rightOK {
			return false
		}
		leftTag, leftIsString := left[typed.Discriminator].(string)
		rightTag, rightIsString := right[typed.Discriminator].(string)
		if !leftIsString || !rightIsString || leftTag != rightTag {
			return false
		}
		for _, variant := range typed.Variants {
			if tag, ok := spec.VariantTag(typed, variant); ok && tag == leftTag {
				return equivalent(spec, variant, a, b)
			}
		}
		return false
	case model.Ref:
		decl, found := spec.Lookup(typed.Name)
		return found && equivalent(spec, decl.Type, a, b)
	}
	return false
}
