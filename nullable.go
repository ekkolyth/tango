package tango

import (
	"bytes"
	"encoding/json"
)

type nullableState uint8

const (
	nullableUnspecified nullableState = iota
	nullableNull
	nullableValue
)

// Nullable tells a field left out of the JSON apart from one sent as null
type Nullable[T any] struct {
	state nullableState
	// pointer so a struct can hold a Nullable of its own type
	value *T
}

func NewNullableWithValue[T any](v T) Nullable[T] {
	return Nullable[T]{state: nullableValue, value: &v}
}

func NewNullNullable[T any]() Nullable[T] {
	return Nullable[T]{state: nullableNull}
}

func (n Nullable[T]) IsSpecified() bool {
	return n.state != nullableUnspecified
}

func (n Nullable[T]) IsNull() bool {
	return n.state == nullableNull
}

func (n Nullable[T]) Get() (T, bool) {
	if n.state != nullableValue {
		var zero T
		return zero, false
	}
	return *n.value, true
}

// IsZero lets `omitzero` drop a field that was left out
func (n Nullable[T]) IsZero() bool {
	return n.state == nullableUnspecified
}

func (n Nullable[T]) MarshalJSON() ([]byte, error) {
	if n.state != nullableValue {
		return []byte("null"), nil
	}
	return json.Marshal(*n.value)
}

func (n *Nullable[T]) UnmarshalJSON(data []byte) error {
	if bytes.Equal(bytes.TrimSpace(data), []byte("null")) {
		*n = NewNullNullable[T]()
		return nil
	}
	var value T
	if err := json.Unmarshal(data, &value); err != nil {
		return err
	}
	*n = NewNullableWithValue(value)
	return nil
}
