package model

type Pos struct{ Line, Col int }

type Spec struct{ Decls []Decl } // in spec order

func (s *Spec) Lookup(name string) (Decl, bool) {
	for _, decl := range s.Decls {
		if decl.Name == name {
			return decl, true
		}
	}
	return Decl{}, false
}

// VariantTag returns the Literal value of the variant Object's discriminator
// field. ok is false when the variant or the field is missing or not a Literal.
func (s *Spec) VariantTag(u Union, variant Ref) (tag string, ok bool) {
	decl, found := s.Lookup(variant.Name)
	if !found {
		return "", false
	}
	object, isObject := decl.Type.(Object)
	if !isObject {
		return "", false
	}
	for _, field := range object.Fields {
		if field.Name != u.Discriminator {
			continue
		}
		literal, isLiteral := field.Type.(Literal)
		if !isLiteral {
			return "", false
		}
		return literal.Value, true
	}
	return "", false
}

// ContainsTemporal reports whether t holds a DateTime or Date primitive,
// following Refs. It is the one implementation of that question; the checker
// and the TS emitter both call it.
func (s *Spec) ContainsTemporal(t Type) bool {
	return s.containsTemporal(t, map[string]bool{})
}

func (s *Spec) containsTemporal(t Type, visited map[string]bool) bool {
	switch typed := t.(type) {
	case Primitive:
		return typed.Kind == DateTime || typed.Kind == Date
	case Array:
		return s.containsTemporal(typed.Elem, visited)
	case Map:
		return s.containsTemporal(typed.Value, visited)
	case Object:
		for _, field := range typed.Fields {
			if s.containsTemporal(field.Type, visited) {
				return true
			}
		}
	case Union:
		for _, variant := range typed.Variants {
			if s.containsTemporal(variant, visited) {
				return true
			}
		}
	case Ref:
		if visited[typed.Name] {
			return false
		}
		visited[typed.Name] = true
		decl, found := s.Lookup(typed.Name)
		return found && s.containsTemporal(decl.Type, visited)
	}
	return false
}

type Decl struct {
	Name string
	Doc  string
	Type Type
	Pos  Pos
}

type Type interface{ isType() }

type PrimitiveKind int

const (
	String PrimitiveKind = iota
	Boolean
	Int32
	Int64
	Float64
	DateTime
	Date
	UUID
)

// Number is a JSON number literal kept exactly as the spec wrote it.
type Number string

type Primitive struct {
	Kind             PrimitiveKind
	MinLength        *int
	MaxLength        *int
	Pattern          *string
	PatternPos       Pos
	Minimum          *Number
	Maximum          *Number
	ExclusiveMinimum *Number
	ExclusiveMaximum *Number
	Pos              Pos
}

type Literal struct{ Value string }

type Enum struct{ Values []string }

type Array struct {
	Elem     Type
	MinItems *int
	MaxItems *int
	Pos      Pos
}

type Map struct{ Value Type }

type Object struct{ Fields []Field } // in spec order

type Field struct {
	Name     string
	Doc      string
	Type     Type
	Required bool
	Nullable bool
	Pos      Pos
}

type Union struct {
	Discriminator string
	Variants      []Ref
	Mapping       map[string]string // tag → declaration name; nil when the spec gave none
	Pos           Pos
}

type Ref struct {
	Name string
	Pos  Pos
}

// Invalid marks a schema the reader refused, so references to its declaration
// still resolve and the checker reports no follow-on errors. Emitters never
// receive a Spec containing one.
type Invalid struct{}

func (Primitive) isType() {}
func (Literal) isType()   {}
func (Enum) isType()      {}
func (Array) isType()     {}
func (Map) isType()       {}
func (Object) isType()    {}
func (Union) isType()     {}
func (Ref) isType()       {}
func (Invalid) isType()   {}
