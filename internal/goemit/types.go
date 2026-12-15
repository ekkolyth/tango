package goemit

import (
	"fmt"

	"github.com/ekkolyth/tango/internal/model"
)

// nilable reports whether the Go type for t already has a nil value that can
// stand for "absent" or "null", so a field of it needs no pointer.
func nilable(spec *model.Spec, t model.Type) bool {
	switch typed := t.(type) {
	case model.Array, model.Map:
		return true
	case model.Ref:
		decl, found := spec.Lookup(typed.Name)
		if !found {
			return false
		}
		switch decl.Type.(type) {
		case model.Array, model.Map, model.Union:
			return true
		}
	}
	return false
}

// typeExpr returns the Go type expression for t and records the imports it needs.
func (e *emitter) typeExpr(t model.Type) (string, error) {
	switch typed := t.(type) {
	case model.Primitive:
		return e.primitiveExpr(typed.Kind), nil
	case model.Array:
		elem, err := e.typeExpr(typed.Elem)
		if err != nil {
			return "", err
		}
		return "[]" + elem, nil
	case model.Map:
		value, err := e.typeExpr(typed.Value)
		if err != nil {
			return "", err
		}
		return "map[string]" + value, nil
	case model.Ref:
		return typed.Name, nil
	}
	return "", fmt.Errorf("goemit: cannot write %T as a Go type", t)
}

func (e *emitter) primitiveExpr(kind model.PrimitiveKind) string {
	switch kind {
	case model.Boolean:
		return "bool"
	case model.Int32:
		return "int32"
	case model.Int64:
		return "int64"
	case model.Float64:
		return "float64"
	case model.DateTime:
		e.usesTime = true
		return "time.Time"
	case model.Date:
		e.usesTango = true
		return "tango.Date"
	}
	return "string"
}

// fieldType returns the Go type and json tag options for a field, following
// the wrapping table: optional and nullable decide pointer, Nullable, omitzero.
func (e *emitter) fieldType(field model.Field) (goType, options string, err error) {
	base, err := e.typeExpr(field.Type)
	if err != nil {
		return "", "", err
	}
	switch {
	case field.Required && !field.Nullable:
		return base, "", nil
	case field.Required:
		return e.pointerUnlessNilable(base, field.Type), "", nil
	case !field.Nullable:
		return e.pointerUnlessNilable(base, field.Type), ",omitzero", nil
	}
	e.usesTango = true
	return "tango.Nullable[" + base + "]", ",omitzero", nil
}

func (e *emitter) pointerUnlessNilable(base string, t model.Type) string {
	if nilable(e.spec, t) {
		return base
	}
	return "*" + base
}
