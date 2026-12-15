package tango

import (
	"encoding/json"
	"testing"
)

type holder struct {
	N Nullable[string] `json:"n,omitzero"`
}

type node struct {
	Parent Nullable[node] `json:"parent,omitzero"`
}

func TestNullableState(t *testing.T) {
	tests := []struct {
		name              string
		input             Nullable[string]
		expectedSpecified bool
		expectedNull      bool
		expectedValue     string
		expectedOK        bool
		expectedJSON      string
	}{
		{"zero value", Nullable[string]{}, false, false, "", false, `{}`},
		{"null", NewNullNullable[string](), true, true, "", false, `{"n":null}`},
		{"value", NewNullableWithValue("x"), true, false, "x", true, `{"n":"x"}`},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := test.input.IsSpecified(); got != test.expectedSpecified {
				t.Errorf("IsSpecified() = %v, expected %v", got, test.expectedSpecified)
			}
			if got := test.input.IsNull(); got != test.expectedNull {
				t.Errorf("IsNull() = %v, expected %v", got, test.expectedNull)
			}
			gotValue, gotOK := test.input.Get()
			if gotValue != test.expectedValue || gotOK != test.expectedOK {
				t.Errorf("Get() = %q, %v, expected %q, %v", gotValue, gotOK, test.expectedValue, test.expectedOK)
			}
			if got := test.input.IsZero(); got != !test.expectedSpecified {
				t.Errorf("IsZero() = %v, expected %v", got, !test.expectedSpecified)
			}

			encoded, err := json.Marshal(holder{N: test.input})
			if err != nil {
				t.Fatalf("Marshal: %v", err)
			}
			if string(encoded) != test.expectedJSON {
				t.Errorf("Marshal = %s, expected %s", encoded, test.expectedJSON)
			}
		})
	}
}

func TestNullableDecode(t *testing.T) {
	tests := []struct {
		name              string
		input             string
		expectedSpecified bool
		expectedNull      bool
		expectedValue     string
		expectedOK        bool
		expectedErr       bool
	}{
		{"absent", `{}`, false, false, "", false, false},
		{"null", `{"n":null}`, true, true, "", false, false},
		{"value", `{"n":"x"}`, true, false, "x", true, false},
		{"wrong type", `{"n":5}`, false, false, "", false, true},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			var decoded holder
			err := json.Unmarshal([]byte(test.input), &decoded)
			if (err != nil) != test.expectedErr {
				t.Fatalf("Unmarshal error = %v, expected error %v", err, test.expectedErr)
			}
			if test.expectedErr {
				return
			}
			if got := decoded.N.IsSpecified(); got != test.expectedSpecified {
				t.Errorf("IsSpecified() = %v, expected %v", got, test.expectedSpecified)
			}
			if got := decoded.N.IsNull(); got != test.expectedNull {
				t.Errorf("IsNull() = %v, expected %v", got, test.expectedNull)
			}
			gotValue, gotOK := decoded.N.Get()
			if gotValue != test.expectedValue || gotOK != test.expectedOK {
				t.Errorf("Get() = %q, %v, expected %q, %v", gotValue, gotOK, test.expectedValue, test.expectedOK)
			}
		})
	}
}

func TestNullableMarshalZeroValueDirect(t *testing.T) {
	encoded, err := Nullable[string]{}.MarshalJSON()
	if err != nil {
		t.Fatalf("MarshalJSON: %v", err)
	}
	if string(encoded) != "null" {
		t.Errorf("MarshalJSON = %s, expected null", encoded)
	}
}

func TestNullableSelfReferential(t *testing.T) {
	root := node{Parent: NewNullableWithValue(node{Parent: NewNullNullable[node]()})}
	encoded, err := json.Marshal(root)
	if err != nil {
		t.Fatalf("Marshal: %v", err)
	}
	expected := `{"parent":{"parent":null}}`
	if string(encoded) != expected {
		t.Errorf("Marshal = %s, expected %s", encoded, expected)
	}

	var decoded node
	if err := json.Unmarshal(encoded, &decoded); err != nil {
		t.Fatalf("Unmarshal: %v", err)
	}
	parent, ok := decoded.Parent.Get()
	if !ok || !parent.Parent.IsNull() {
		t.Errorf("round trip lost nesting: %+v", decoded)
	}
}
