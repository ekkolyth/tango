package goemit

import (
	"bytes"
	"fmt"
	"strconv"
	"strings"

	"github.com/ekkolyth/tango/internal/model"
	"github.com/ekkolyth/tango/internal/naming"
	"github.com/ekkolyth/tango/internal/wire"
)

// validateMethods writes the tangoValidate method that checks the value rules
// of a declared type, and the Validate method that wraps its issues.
func (e *emitter) validateMethods(decl model.Decl) error {
	var checks bytes.Buffer
	if err := e.validateDecl(&checks, decl); err != nil {
		return err
	}
	e.usesTango = true
	fmt.Fprintf(&e.body, "func (v %s) tangoValidate(path string, issues *[]tango.Issue) {\n%s}\n\n", decl.Name, checks.String())
	fmt.Fprintf(&e.body, "func (v %s) Validate() error {\nvar issues []tango.Issue\nv.tangoValidate(\"\", &issues)\nif len(issues) == 0 {\nreturn nil\n}\nreturn &tango.ValidationError{Issues: issues}\n}\n\n", decl.Name)
	return nil
}

func (e *emitter) validateDecl(out *bytes.Buffer, decl model.Decl) error {
	switch typed := decl.Type.(type) {
	case model.Object:
		for _, field := range typed.Fields {
			if _, isLiteral := field.Type.(model.Literal); isLiteral {
				continue
			}
			if err := e.validateField(out, field); err != nil {
				return err
			}
		}
	case model.Enum:
		e.validateEnum(out, typed)
	default:
		underlying, err := e.typeExpr(decl.Type)
		if err != nil {
			return err
		}
		var checks bytes.Buffer
		if err := e.validateValue(&checks, decl.Type, "value", "path", 0); err != nil {
			return err
		}
		if checks.Len() > 0 {
			fmt.Fprintf(out, "value := %s(v)\n", underlying)
			out.Write(checks.Bytes())
		}
	}
	return nil
}

func (e *emitter) validateEnum(out *bytes.Buffer, enum model.Enum) {
	quoted := make([]string, len(enum.Values))
	for index, value := range enum.Values {
		quoted[index] = strconv.Quote(value)
	}
	list := strings.Join(quoted, ", ")
	fmt.Fprintf(out, "switch string(v) {\ncase %s:\ndefault:\n", list)
	e.appendIssue(out, "path", "must be one of "+list)
	out.WriteString("}\n")
}

// validateField checks one struct field, reaching through the pointer or
// Nullable that holds an optional or nullable value and skipping it when
// there is none.
func (e *emitter) validateField(out *bytes.Buffer, field model.Field) error {
	access := "v." + naming.GoField(field.Name)
	var checks bytes.Buffer
	var err error
	switch e.fieldWrap(field) {
	case wrapPointer:
		err = e.validateValue(&checks, field.Type, "fieldValue", "fieldPath", 0)
		if checks.Len() > 0 {
			checks = wrapChecks(checks, fmt.Sprintf("if %s != nil {\nfieldValue := *%s\n", access, access))
		}
	case wrapNullable:
		err = e.validateValue(&checks, field.Type, "fieldValue", "fieldPath", 0)
		if checks.Len() > 0 {
			checks = wrapChecks(checks, fmt.Sprintf("if fieldValue, present := %s.Get(); present {\n", access))
		}
	default:
		err = e.validateValue(&checks, field.Type, access, "fieldPath", 0)
		// nil is the absent or null value only when the field may be left out
		// or null; a required non-null field sends nil as []
		if checks.Len() > 0 && (!field.Required || field.Nullable) && nilable(e.spec, field.Type) {
			checks = wrapChecks(checks, fmt.Sprintf("if %s != nil {\n", access))
		}
	}
	if err != nil {
		return err
	}
	if checks.Len() == 0 {
		return nil
	}
	e.useHelper("tangoJoin")
	fmt.Fprintf(out, "{\nfieldPath := tangoJoin(path, %s)\n%s}\n", strconv.Quote(field.Name), checks.String())
	return nil
}

func wrapChecks(checks bytes.Buffer, opening string) bytes.Buffer {
	var wrapped bytes.Buffer
	wrapped.WriteString(opening)
	wrapped.Write(checks.Bytes())
	wrapped.WriteString("}\n")
	return wrapped
}

// validateValue writes the checks for the Go value access of type t, and
// nothing when t has no rules. path is a Go expression for the issue path;
// depth keeps the names of nested loop variables apart.
func (e *emitter) validateValue(out *bytes.Buffer, t model.Type, access, path string, depth int) error {
	switch typed := t.(type) {
	case model.Primitive:
		e.validatePrimitive(out, typed, access, path)
	case model.Ref:
		return e.validateRef(out, typed, access, path, depth)
	case model.Array:
		return e.validateArray(out, typed, access, path, depth)
	case model.Map:
		return e.validateMap(out, typed, access, path, depth)
	default:
		return fmt.Errorf("goemit: cannot validate %T", t)
	}
	return nil
}

func (e *emitter) validateRef(out *bytes.Buffer, ref model.Ref, access, path string, depth int) error {
	union, isUnion := e.unionDecl(ref)
	if !isUnion {
		fmt.Fprintf(out, "%s.tangoValidate(%s, issues)\n", access, path)
		return nil
	}
	variantName := fmt.Sprintf("variant%d", depth)
	fmt.Fprintf(out, "switch %s := %s.(type) {\n", variantName, access)
	for _, variant := range union.Type.(model.Union).Variants {
		fmt.Fprintf(out, "case %[1]s:\n%[2]s.tangoValidate(%[3]s, issues)\ncase *%[1]s:\nif %[2]s != nil {\n%[2]s.tangoValidate(%[3]s, issues)\n}\n",
			variant.Name, variantName, path)
	}
	out.WriteString("}\n")
	return nil
}

func (e *emitter) validateArray(out *bytes.Buffer, array model.Array, access, path string, depth int) error {
	var rules bytes.Buffer
	if array.MinItems != nil {
		fmt.Fprintf(&rules, "if len(%s) < %d {\n", access, *array.MinItems)
		e.appendIssue(&rules, path, fmt.Sprintf("must have at least %d items", *array.MinItems))
		rules.WriteString("}\n")
	}
	if array.MaxItems != nil {
		fmt.Fprintf(&rules, "if len(%s) > %d {\n", access, *array.MaxItems)
		e.appendIssue(&rules, path, fmt.Sprintf("must have at most %d items", *array.MaxItems))
		rules.WriteString("}\n")
	}
	elements, err := e.validateElements(array.Elem, depth)
	if err != nil {
		return err
	}
	if rules.Len() == 0 && elements.Len() == 0 {
		return nil
	}
	out.Write(rules.Bytes())
	if elements.Len() > 0 {
		e.use("fmt")
		fmt.Fprintf(out, "for index%[1]d, item%[1]d := range %[2]s {\nelementPath%[1]d := fmt.Sprintf(\"%%s[%%d]\", %[3]s, index%[1]d)\n", depth, access, path)
		out.Write(elements.Bytes())
		out.WriteString("}\n")
	}
	return nil
}

// validateMap visits the values in sorted key order so issues come out the
// same on every run.
func (e *emitter) validateMap(out *bytes.Buffer, mapType model.Map, access, path string, depth int) error {
	elements, err := e.validateElements(mapType.Value, depth)
	if err != nil || elements.Len() == 0 {
		return err
	}
	e.use("fmt", "maps", "slices")
	fmt.Fprintf(out, "for _, key%[1]d := range slices.Sorted(maps.Keys(%[2]s)) {\nitem%[1]d := %[2]s[key%[1]d]\nelementPath%[1]d := fmt.Sprintf(\"%%s[%%q]\", %[3]s, key%[1]d)\n", depth, access, path)
	out.Write(elements.Bytes())
	out.WriteString("}\n")
	return nil
}

// validateElements writes the checks for one element of an array or map,
// named item<depth> with its path in elementPath<depth>.
func (e *emitter) validateElements(elem model.Type, depth int) (bytes.Buffer, error) {
	var elements bytes.Buffer
	err := e.validateValue(&elements, elem, fmt.Sprintf("item%d", depth), fmt.Sprintf("elementPath%d", depth), depth+1)
	return elements, err
}

func (e *emitter) validatePrimitive(out *bytes.Buffer, primitive model.Primitive, access, path string) {
	switch primitive.Kind {
	case model.Int64:
		fmt.Fprintf(out, "if %s < %d || %s > %d {\n", access, wire.MinSafeInteger, access, wire.MaxSafeInteger)
		e.appendIssue(out, path, fmt.Sprintf("must be between %d and %d", wire.MinSafeInteger, wire.MaxSafeInteger))
		out.WriteString("}\n")
	case model.UUID:
		e.useHelper("tangoIsUUID")
		fmt.Fprintf(out, "if !tangoIsUUID(%s) {\n", access)
		e.appendIssue(out, path, "must be a UUID")
		out.WriteString("}\n")
	}
	if primitive.MinLength != nil || primitive.MaxLength != nil {
		e.use("unicode/utf8")
	}
	if primitive.MinLength != nil {
		fmt.Fprintf(out, "if utf8.RuneCountInString(%s) < %d {\n", access, *primitive.MinLength)
		e.appendIssue(out, path, fmt.Sprintf("must be at least %d characters long", *primitive.MinLength))
		out.WriteString("}\n")
	}
	if primitive.MaxLength != nil {
		fmt.Fprintf(out, "if utf8.RuneCountInString(%s) > %d {\n", access, *primitive.MaxLength)
		e.appendIssue(out, path, fmt.Sprintf("must be at most %d characters long", *primitive.MaxLength))
		out.WriteString("}\n")
	}
	if primitive.Pattern != nil {
		fmt.Fprintf(out, "if !%s.MatchString(%s) {\n", e.patternVar(*primitive.Pattern), access)
		e.appendIssue(out, path, "must match pattern "+*primitive.Pattern)
		out.WriteString("}\n")
	}
	bounds := []struct {
		limit     *model.Number
		violation string
		message   string
	}{
		{limit: primitive.Minimum, violation: "<", message: "must be at least "},
		{limit: primitive.Maximum, violation: ">", message: "must be at most "},
		{limit: primitive.ExclusiveMinimum, violation: "<=", message: "must be greater than "},
		{limit: primitive.ExclusiveMaximum, violation: ">=", message: "must be less than "},
	}
	for _, bound := range bounds {
		if bound.limit == nil {
			continue
		}
		fmt.Fprintf(out, "if %s %s %s {\n", access, bound.violation, string(*bound.limit))
		e.appendIssue(out, path, bound.message+string(*bound.limit))
		out.WriteString("}\n")
	}
}

func (e *emitter) appendIssue(out *bytes.Buffer, path, message string) {
	e.usesTango = true
	fmt.Fprintf(out, "*issues = append(*issues, tango.Issue{Path: %s, Message: %s})\n", path, strconv.Quote(message))
}

// patternVar registers a pattern and returns the package-level variable that
// holds its compiled form. The (?s) flag makes . match line breaks as the
// JavaScript s flag does.
func (e *emitter) patternVar(pattern string) string {
	e.use("regexp")
	e.patterns = append(e.patterns, pattern)
	return "tangoPattern" + strconv.Itoa(len(e.patterns)-1)
}

func (e *emitter) patternSource() string {
	var source strings.Builder
	for index, pattern := range e.patterns {
		fmt.Fprintf(&source, "var tangoPattern%d = regexp.MustCompile(\"(?s)\" + %s)\n\n", index, strconv.Quote(pattern))
	}
	return source.String()
}
