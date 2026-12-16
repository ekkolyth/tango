package model

import "slices"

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

// Resolve returns the declaration t names. ok is false when t is not a Ref or
// names nothing declared.
func (s *Spec) Resolve(t Type) (decl Decl, ok bool) {
	ref, isRef := t.(Ref)
	if !isRef {
		return Decl{}, false
	}
	return s.Lookup(ref.Name)
}

// DiscriminatorField returns the property of object that holds the union's tag
func (u Union) DiscriminatorField(object Object) (Field, bool) {
	index := slices.IndexFunc(object.Fields, func(field Field) bool { return field.Name == u.Discriminator })
	if index < 0 {
		return Field{}, false
	}
	return object.Fields[index], true
}

// IsDiscriminator reports whether property is the discriminator of a union
// that lists the declaration owner as a variant.
func (s *Spec) IsDiscriminator(owner, property string) bool {
	for _, decl := range s.Decls {
		union, isUnion := decl.Type.(Union)
		if !isUnion || union.Discriminator != property {
			continue
		}
		for _, variant := range union.Variants {
			if variant.Name == owner {
				return true
			}
		}
	}
	return false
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
	field, found := u.DiscriminatorField(object)
	if !found {
		return "", false
	}
	literal, isLiteral := field.Type.(Literal)
	if !isLiteral {
		return "", false
	}
	return literal.Value, true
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

// Edges returns, for each declaration in spec order, the indexes of the
// declarations its type names.
func (s *Spec) Edges() [][]int {
	indexOf := make(map[string]int, len(s.Decls))
	for index, decl := range s.Decls {
		indexOf[decl.Name] = index
	}
	edges := make([][]int, len(s.Decls))
	for index, decl := range s.Decls {
		for _, name := range RefNames(decl.Type) {
			if target, found := indexOf[name]; found {
				edges[index] = append(edges[index], target)
			}
		}
	}
	return edges
}

// Recursive returns the names of the declarations that can reach themselves
// through Refs: those in a reference loop and those that name themselves.
func (s *Spec) Recursive() map[string]bool {
	edges := s.Edges()
	recursive := map[string]bool{}
	for _, members := range StronglyConnected(edges) {
		if len(members) > 1 || slices.Contains(edges[members[0]], members[0]) {
			for _, member := range members {
				recursive[s.Decls[member].Name] = true
			}
		}
	}
	return recursive
}

// without following Refs
func Walk(t Type, visit func(Type)) {
	visit(t)
	switch typed := t.(type) {
	case Array:
		Walk(typed.Elem, visit)
	case Map:
		Walk(typed.Value, visit)
	case Object:
		for _, field := range typed.Fields {
			Walk(field.Type, visit)
		}
	case Union:
		for _, variant := range typed.Variants {
			Walk(variant, visit)
		}
	}
}

// in order of appearance
func RefNames(t Type) []string {
	var names []string
	Walk(t, func(nested Type) {
		if ref, ok := nested.(Ref); ok {
			names = append(names, ref.Name)
		}
	})
	return names
}

// StronglyConnected returns the strongly connected components of the graph,
// each sorted ascending. A node with no cycle through it is its own component.
func StronglyConnected(edges [][]int) [][]int {
	count := len(edges)
	const unvisited = -1
	index := make([]int, count)
	lowLink := make([]int, count)
	onStack := make([]bool, count)
	for node := range index {
		index[node] = unvisited
	}
	var stack []int
	var components [][]int
	next := 0

	var visit func(node int)
	visit = func(node int) {
		index[node], lowLink[node] = next, next
		next++
		stack = append(stack, node)
		onStack[node] = true
		for _, target := range edges[node] {
			if index[target] == unvisited {
				visit(target)
				lowLink[node] = min(lowLink[node], lowLink[target])
			} else if onStack[target] {
				lowLink[node] = min(lowLink[node], index[target])
			}
		}
		if lowLink[node] != index[node] {
			return
		}
		var component []int
		for {
			top := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			onStack[top] = false
			component = append(component, top)
			if top == node {
				break
			}
		}
		slices.Sort(component)
		components = append(components, component)
	}
	for node := range edges {
		if index[node] == unvisited {
			visit(node)
		}
	}
	return components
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

// literal as written in the spec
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

// Bound is one numeric limit of a Primitive
type Bound struct {
	Keyword string // as written in the spec
	Limit   *Number
}

// Bounds lists the four numeric limits in a fixed order, set or not
func (p Primitive) Bounds() []Bound {
	return []Bound{
		{Keyword: "minimum", Limit: p.Minimum},
		{Keyword: "maximum", Limit: p.Maximum},
		{Keyword: "exclusiveMinimum", Limit: p.ExclusiveMinimum},
		{Keyword: "exclusiveMaximum", Limit: p.ExclusiveMaximum},
	}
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
