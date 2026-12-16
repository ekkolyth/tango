package goemit

import (
	"bytes"
	"fmt"

	"github.com/ekkolyth/tango/internal/model"
)

// a date-time, or an array or map of one at any depth; a named type checks itself in its own MarshalJSON
func holdsDateTime(t model.Type) bool {
	switch typed := t.(type) {
	case model.Primitive:
		return typed.Kind == model.DateTime
	case model.Array:
		return holdsDateTime(typed.Elem)
	case model.Map:
		return holdsDateTime(typed.Value)
	}
	return false
}

// reaches through the pointer or Nullable holding an optional or nullable value, skipping it when there is none
func (e *emitter) fieldDateTimeCheck(field model.Field, name, access string) {
	if !holdsDateTime(field.Type) {
		return
	}
	fail := func(path string) string {
		return fmt.Sprintf("if failure == nil {\nfailure = tangoAt(%s, err)\n}\n", path)
	}
	var checks bytes.Buffer
	switch e.fieldWrap(field) {
	case wrapPointer:
		fmt.Fprintf(&checks, "if %[1]s != nil {\nfieldValue := *%[1]s\n", access)
		e.dateTimeChecks(&checks, field.Type, "fieldValue", name, 0, fail)
		checks.WriteString("}\n")
	case wrapNullable:
		fmt.Fprintf(&checks, "if fieldValue, present := %s.Get(); present {\n", access)
		e.dateTimeChecks(&checks, field.Type, "fieldValue", name, 0, fail)
		checks.WriteString("}\n")
	default:
		e.dateTimeChecks(&checks, field.Type, access, name, 0, fail)
	}
	fmt.Fprintf(&e.body, "{\n%s}\n", checks.String())
}

// path is a Go expression for the error path; fail turns a path expression into the statements that report err
func (e *emitter) dateTimeChecks(out *bytes.Buffer, t model.Type, access, path string, depth int, fail func(path string) string) {
	if !holdsDateTime(t) {
		return
	}
	switch typed := t.(type) {
	case model.Primitive:
		e.useHelper("tangoCheckDateTime")
		e.useHelper("tangoAt")
		fmt.Fprintf(out, "if err := tangoCheckDateTime(%s); err != nil {\n%s}\n", access, fail(path))
	case model.Array:
		e.use("fmt")
		fmt.Fprintf(out, "for index%[1]d, item%[1]d := range %[2]s {\nelementPath%[1]d := fmt.Sprintf(\"%%s[%%d]\", %[3]s, index%[1]d)\n", depth, access, path)
		e.dateTimeChecks(out, typed.Elem, fmt.Sprintf("item%d", depth), fmt.Sprintf("elementPath%d", depth), depth+1, fail)
		out.WriteString("}\n")
	case model.Map:
		e.use("fmt", "maps", "slices")
		fmt.Fprintf(out, "for _, key%[1]d := range slices.Sorted(maps.Keys(%[2]s)) {\nitem%[1]d := %[2]s[key%[1]d]\nelementPath%[1]d := fmt.Sprintf(\"%%s[%%q]\", %[3]s, key%[1]d)\n", depth, access, path)
		e.dateTimeChecks(out, typed.Value, fmt.Sprintf("item%d", depth), fmt.Sprintf("elementPath%d", depth), depth+1, fail)
		out.WriteString("}\n")
	}
}
