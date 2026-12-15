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

// fieldWrap says how a field's Go type holds optional and nullable.
type fieldWrap int

const (
	// wrapNone is the bare type, or a nil-able type that is its own absent value
	wrapNone fieldWrap = iota
	wrapPointer
	wrapNullable
)

func (e *emitter) fieldWrap(field model.Field) fieldWrap {
	switch {
	case field.Required && !field.Nullable:
		return wrapNone
	case field.Required, !field.Nullable:
		if nilable(e.spec, field.Type) {
			return wrapNone
		}
		return wrapPointer
	}
	return wrapNullable
}

// fieldType returns the Go type and json tag options for a field, following
// the wrapping table: optional and nullable decide pointer, Nullable, omitzero.
func (e *emitter) fieldType(field model.Field) (goType, options string, err error) {
	base, err := e.typeExpr(field.Type)
	if err != nil {
		return "", "", err
	}
	if !field.Required {
		options = ",omitzero"
	}
	switch e.fieldWrap(field) {
	case wrapPointer:
		return "*" + base, options, nil
	case wrapNullable:
		e.usesTango = true
		return "tango.Nullable[" + base + "]", options, nil
	}
	return base, options, nil
}
