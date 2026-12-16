package model

import "testing"

func testSpec() *Spec {
	return &Spec{Decls: []Decl{
		{Name: "User", Type: Object{Fields: []Field{
			{Name: "createdAt", Type: Primitive{Kind: DateTime}},
			{Name: "address", Type: Ref{Name: "Address"}},
		}}},
		{Name: "Address", Type: Object{Fields: []Field{
			{Name: "city", Type: Primitive{Kind: String}},
		}}},
		{Name: "Circle", Type: Object{Fields: []Field{
			{Name: "kind", Type: Literal{Value: "circle"}, Required: true},
		}}},
		{Name: "Shape", Type: Union{Discriminator: "kind", Variants: []Ref{{Name: "Circle"}}}},
	}}
}

func TestSpecLookup(t *testing.T) {
	spec := testSpec()

	if decl, ok := spec.Lookup("User"); !ok || decl.Name != "User" {
		t.Errorf("Lookup(User) = %v, %v, expected the User declaration", decl, ok)
	}
	if _, ok := spec.Lookup("Nope"); ok {
		t.Error("Lookup(Nope) found a declaration, expected none")
	}
}

func TestSpecVariantTag(t *testing.T) {
	spec := testSpec()
	union := Union{Discriminator: "kind"}

	tests := []struct {
		name        string
		variant     Ref
		expectedTag string
		expectedOK  bool
	}{
		{name: "literal discriminator", variant: Ref{Name: "Circle"}, expectedTag: "circle", expectedOK: true},
		{name: "object without the field", variant: Ref{Name: "Address"}, expectedTag: "", expectedOK: false},
		{name: "missing declaration", variant: Ref{Name: "Nope"}, expectedTag: "", expectedOK: false},
		{name: "not an object", variant: Ref{Name: "Shape"}, expectedTag: "", expectedOK: false},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			gotTag, gotOK := spec.VariantTag(union, test.variant)
			if gotTag != test.expectedTag || gotOK != test.expectedOK {
				t.Errorf("VariantTag() = %q, %v, expected %q, %v", gotTag, gotOK, test.expectedTag, test.expectedOK)
			}
		})
	}
}

func TestSpecVariantTagNonLiteralField(t *testing.T) {
	spec := &Spec{Decls: []Decl{
		{Name: "Loose", Type: Object{Fields: []Field{{Name: "kind", Type: Primitive{Kind: String}}}}},
	}}
	if tag, ok := spec.VariantTag(Union{Discriminator: "kind"}, Ref{Name: "Loose"}); ok || tag != "" {
		t.Errorf("VariantTag() = %q, %v, expected \"\", false", tag, ok)
	}
}

func TestSpecContainsTemporal(t *testing.T) {
	spec := testSpec()
	spec.Decls = append(spec.Decls,
		Decl{Name: "Node", Type: Object{Fields: []Field{
			{Name: "next", Type: Ref{Name: "Node"}},
			{Name: "label", Type: Primitive{Kind: String}},
		}}},
		Decl{Name: "Dates", Type: Array{Elem: Primitive{Kind: Date}}},
		Decl{Name: "ByTime", Type: Map{Value: Ref{Name: "User"}}},
		Decl{Name: "Event", Type: Object{Fields: []Field{{Name: "at", Type: Primitive{Kind: DateTime}}}}},
		Decl{Name: "Occurrence", Type: Union{Discriminator: "kind", Variants: []Ref{{Name: "Event"}}}},
	)

	tests := []struct {
		name     string
		input    Type
		expected bool
	}{
		{name: "ref to object holding a date-time", input: Ref{Name: "User"}, expected: true},
		{name: "ref to object without one", input: Ref{Name: "Address"}, expected: false},
		{name: "self-referencing object", input: Ref{Name: "Node"}, expected: false},
		{name: "array of dates", input: Ref{Name: "Dates"}, expected: true},
		{name: "map to a temporal ref", input: Ref{Name: "ByTime"}, expected: true},
		{name: "union of a variant holding a date-time", input: Ref{Name: "Occurrence"}, expected: true},
		{name: "union of a variant without one", input: Ref{Name: "Shape"}, expected: false},
		{name: "missing declaration", input: Ref{Name: "Nope"}, expected: false},
		{name: "plain string", input: Primitive{Kind: String}, expected: false},
		{name: "uuid", input: Primitive{Kind: UUID}, expected: false},
		{name: "invalid", input: Invalid{}, expected: false},
		{name: "nil", input: nil, expected: false},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := spec.ContainsTemporal(test.input); got != test.expected {
				t.Errorf("ContainsTemporal() = %v, expected %v", got, test.expected)
			}
		})
	}
}

func TestSpecContainsTemporalFindsDateBehindCycle(t *testing.T) {
	spec := &Spec{Decls: []Decl{
		{Name: "A", Type: Object{Fields: []Field{{Name: "b", Type: Ref{Name: "B"}}}}},
		{Name: "B", Type: Object{Fields: []Field{
			{Name: "a", Type: Ref{Name: "A"}},
			{Name: "at", Type: Primitive{Kind: DateTime}},
		}}},
	}}
	if !spec.ContainsTemporal(Ref{Name: "A"}) {
		t.Error("ContainsTemporal(A) = false, expected true")
	}
}

func TestSpecRecursive(t *testing.T) {
	spec := &Spec{Decls: []Decl{
		{Name: "Self", Type: Object{Fields: []Field{{Name: "next", Type: Ref{Name: "Self"}}}}},
		{Name: "Folder", Type: Object{Fields: []Field{{Name: "files", Type: Array{Elem: Ref{Name: "File"}}}}}},
		{Name: "File", Type: Object{Fields: []Field{{Name: "parent", Type: Ref{Name: "Folder"}}}}},
		{Name: "Plain", Type: Object{Fields: []Field{{Name: "file", Type: Ref{Name: "File"}}}}},
		{Name: "Leaf", Type: Object{}},
	}}

	got := spec.Recursive()
	for _, name := range []string{"Self", "Folder", "File"} {
		if !got[name] {
			t.Errorf("Recursive()[%s] = false, expected true", name)
		}
	}
	for _, name := range []string{"Plain", "Leaf"} {
		if got[name] {
			t.Errorf("Recursive()[%s] = true, expected false", name)
		}
	}
}
