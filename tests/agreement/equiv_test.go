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
		{"int and float spelling", number(model.Int64), `1`, `1.0`, true},
		{"exponent spelling", number(model.Float64), `1e2`, `100`, true},
		{"spelling beyond float64 precision", number(model.Int64), `1.0000000000000001`, `1`, true},
		{"different numbers", number(model.Int64), `1`, `2`, false},
		{"same instant, different offsets", number(model.DateTime), `"2024-01-15T12:30:00+02:00"`, `"2024-01-15T10:30:00Z"`, true},
		{"different instants", number(model.DateTime), `"2024-01-15T12:30:00Z"`, `"2024-01-15T10:30:00Z"`, false},
		{"strings", number(model.String), `"a"`, `"b"`, false},
		{"booleans", number(model.Boolean), `true`, `true`, true},
		{"literal", model.Literal{Value: "x"}, `"x"`, `"y"`, false},
		{"array length", model.Array{Elem: number(model.Int32)}, `[1,2]`, `[1]`, false},
		{"array elements", model.Array{Elem: number(model.Int32)}, `[1,2]`, `[1,2.0]`, true},
		{"map keys", model.Map{Value: number(model.Int32)}, `{"a":1}`, `{"b":1}`, false},
		{"map values", model.Map{Value: number(model.Int32)}, `{"a":1,"b":2}`, `{"b":2.0,"a":1}`, true},
		{"object with undeclared property", model.Ref{Name: "User"}, `{"name":"a"}`, `{"name":"a","extra":1}`, true},
		{"null versus absent", model.Ref{Name: "User"}, `{"name":"a","nickname":null}`, `{"name":"a"}`, false},
		{"both null", model.Ref{Name: "User"}, `{"name":"a","nickname":null}`, `{"name":"a","nickname":null}`, true},
		{"declared field differs", model.Ref{Name: "User"}, `{"name":"a"}`, `{"name":"b"}`, false},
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
		{"same variant", `{"kind":"circle","radius":2}`, `{"kind":"circle","radius":2.0}`, true},
		{"different tags", `{"kind":"circle","radius":2}`, `{"kind":"square","side":2}`, false},
		{"same tag, different value", `{"kind":"circle","radius":2}`, `{"kind":"circle","radius":3}`, false},
		{"unknown tag", `{"kind":"nope"}`, `{"kind":"nope"}`, false},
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
