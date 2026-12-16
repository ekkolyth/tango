package goemit

import (
	"fmt"
	"strconv"

	"github.com/ekkolyth/tango/internal/model"
	"github.com/ekkolyth/tango/internal/naming"
)

// union writes the marker interface, each variant's marker method, and the
// decoder that picks a variant by its discriminator.
func (e *emitter) union(decl model.Decl, union model.Union) error {
	e.useHelper("tangoObject")
	e.useHelper("tangoString")
	e.useHelper("tangoAt")
	e.use("errors", "fmt")

	marker := naming.GoUnionMarker(decl.Name)
	property := strconv.Quote(union.Discriminator)
	e.comment(decl.Doc)
	fmt.Fprintf(&e.body, "type %s interface{ %s() }\n\n", decl.Name, marker)
	for _, variant := range union.Variants {
		fmt.Fprintf(&e.body, "func (%s) %s() {}\n\n", variant.Name, marker)
	}

	fmt.Fprintf(&e.body, "func %s(data []byte) (%s, error) {\n", naming.GoUnionDecoder(decl.Name), decl.Name)
	e.depthCheck(decl, "nil, ")
	e.body.WriteString("fields, err := tangoObject(data)\nif err != nil {\nreturn nil, err\n}\n")
	fmt.Fprintf(&e.body, "raw, present := fields[%[1]s]\nif !present {\nreturn nil, tangoAt(%[1]s, errors.New(%[2]s))\n}\n",
		property, strconv.Quote(fmt.Sprintf("missing required property %q", union.Discriminator)))
	fmt.Fprintf(&e.body, "tag, err := tangoString(raw)\nif err != nil {\nreturn nil, tangoAt(%s, err)\n}\nswitch tag {\n", property)
	for _, variant := range union.Variants {
		tag, ok := e.spec.VariantTag(union, variant)
		if !ok {
			return fmt.Errorf("goemit: variant %s of %s has no %q literal", variant.Name, decl.Name, union.Discriminator)
		}
		fmt.Fprintf(&e.body, "case %s:\nvar value %s\nif err := value.UnmarshalJSON(data); err != nil {\nreturn nil, err\n}\nreturn value, nil\n",
			strconv.Quote(tag), variant.Name)
	}
	fmt.Fprintf(&e.body, "}\nreturn nil, tangoAt(%s, fmt.Errorf(\"unknown %%s %%q\", %s, tag))\n}\n\n", property, property)
	return nil
}

// unionDecl returns the union a Ref names.
func (e *emitter) unionDecl(t model.Type) (model.Decl, bool) {
	ref, isRef := t.(model.Ref)
	if !isRef {
		return model.Decl{}, false
	}
	decl, found := e.spec.Lookup(ref.Name)
	if !found {
		return model.Decl{}, false
	}
	_, isUnion := decl.Type.(model.Union)
	return decl, isUnion
}

// literalDecode requires a Literal property to be present and equal.
func (e *emitter) literalDecode(field model.Field, literal model.Literal) {
	e.useHelper("tangoAt")
	e.useHelper("tangoString")
	e.use("errors")
	name := strconv.Quote(field.Name)
	fmt.Fprintf(&e.body, "{\nraw, present := fields[%[1]s]\nif !present {\nreturn tangoAt(%[1]s, errors.New(%[2]s))\n}\nif text, err := tangoString(raw); err != nil || text != %[3]s {\nreturn tangoAt(%[1]s, errors.New(%[4]s))\n}\n}\n",
		name,
		strconv.Quote(fmt.Sprintf("missing required property %q", field.Name)),
		strconv.Quote(literal.Value),
		strconv.Quote(fmt.Sprintf("property %q must be %q", field.Name, literal.Value)))
}
