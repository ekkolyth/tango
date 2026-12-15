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
		{"literal discriminator", Ref{Name: "Circle"}, "circle", true},
		{"object without the field", Ref{Name: "Address"}, "", false},
		{"missing declaration", Ref{Name: "Nope"}, "", false},
		{"not an object", Ref{Name: "Shape"}, "", false},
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
	)

	tests := []struct {
		name     string
		input    Type
		expected bool
	}{
		{"ref to object holding a date-time", Ref{Name: "User"}, true},
		{"ref to object without one", Ref{Name: "Address"}, false},
		{"self-referencing object", Ref{Name: "Node"}, false},
		{"array of dates", Ref{Name: "Dates"}, true},
		{"map to a temporal ref", Ref{Name: "ByTime"}, true},
		{"missing declaration", Ref{Name: "Nope"}, false},
		{"plain string", Primitive{Kind: String}, false},
		{"uuid", Primitive{Kind: UUID}, false},
		{"invalid", Invalid{}, false},
		{"nil", nil, false},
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
