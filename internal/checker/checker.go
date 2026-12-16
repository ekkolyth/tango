package checker

import (
	"math"
	"math/big"
	"slices"
	"strconv"

	"github.com/ekkolyth/tango/internal/diag"
	"github.com/ekkolyth/tango/internal/model"
	"github.com/ekkolyth/tango/internal/naming"
	"github.com/ekkolyth/tango/internal/wire"
)

// Check reports cross-type problems. It skips any model.Invalid it meets.
func Check(file string, spec *model.Spec) diag.List {
	c := &checker{file: file, spec: spec}
	for _, decl := range spec.Decls {
		if _, invalid := decl.Type.(model.Invalid); invalid {
			continue
		}
		c.walk(decl.Type)
		switch typed := decl.Type.(type) {
		case model.Object:
			c.checkFieldNames(typed)
			c.checkConstFields(decl.Name, typed)
		case model.Union:
			c.checkUnion(typed)
		}
	}
	c.checkGeneratedNames()
	c.reportCycles(c.requiredObjects, `"%s" contains itself through required properties; make one of them optional`)
	c.reportCycles(c.objectFreeRefs, `"%s" refers to itself without passing through an object`)
	return c.diagnostics
}

type checker struct {
	file        string
	spec        *model.Spec
	diagnostics diag.List
}

func (c *checker) add(pos model.Pos, format string, args ...any) {
	c.diagnostics.Add(c.file, pos.Line, pos.Col, format, args...)
}

// walk visits every type nested in t, checking refs and bounds.
func (c *checker) walk(t model.Type) {
	switch typed := t.(type) {
	case model.Ref:
		c.checkDeclared(typed)
	case model.Primitive:
		c.checkPrimitive(typed)
	case model.Array:
		c.checkArray(typed)
		c.walk(typed.Elem)
	case model.Map:
		c.walk(typed.Value)
	case model.Object:
		for _, field := range typed.Fields {
			c.walk(field.Type)
		}
	case model.Union:
		for _, variant := range typed.Variants {
			c.checkDeclared(variant)
		}
	}
}

func (c *checker) checkDeclared(target model.Ref) {
	if _, found := c.spec.Lookup(target.Name); !found {
		c.add(target.Pos, "%q is not declared under components/schemas", target.Name)
	}
}

func (c *checker) checkFieldNames(object model.Object) {
	firstByGoName := map[string]string{}
	for _, field := range object.Fields {
		goName := naming.GoField(field.Name)
		if first, taken := firstByGoName[goName]; taken {
			c.add(field.Pos, "properties %q and %q both become the Go field %q", first, field.Name, goName)
		} else {
			firstByGoName[goName] = field.Name
		}
		if slices.Contains(naming.GoMethods, goName) {
			c.add(field.Pos, "property %q collides with the generated Go method %q", field.Name, goName)
		}
	}
}

// checkConstFields refuses a const that may be absent or null. A union's
// discriminator is reported by the union rule instead.
func (c *checker) checkConstFields(owner string, object model.Object) {
	for _, field := range object.Fields {
		if _, isLiteral := field.Type.(model.Literal); !isLiteral {
			continue
		}
		if field.Required && !field.Nullable {
			continue
		}
		if c.isDiscriminator(owner, field.Name) {
			continue
		}
		c.add(field.Pos, "const property %q must be required and non-null", field.Name)
	}
}

func (c *checker) isDiscriminator(owner, property string) bool {
	for _, decl := range c.spec.Decls {
		union, isUnion := decl.Type.(model.Union)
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

func (c *checker) checkUnion(union model.Union) {
	tags := map[string]string{}
	complete := true
	for _, variant := range union.Variants {
		decl, found := c.spec.Lookup(variant.Name)
		if !found {
			complete = false
			continue
		}
		tag, ok := c.variantTag(union, variant, decl)
		if !ok {
			complete = false
			continue
		}
		if first, taken := tags[tag]; taken {
			c.add(variant.Pos, "union tag %q is used by both %q and %q", tag, first, variant.Name)
			complete = false
			continue
		}
		tags[tag] = variant.Name
	}

	if union.Mapping != nil && complete && !sameMapping(union.Mapping, tags) {
		c.add(union.Pos, "discriminator mapping must list exactly the variants' const values")
	}
}

func sameMapping(left, right map[string]string) bool {
	if len(left) != len(right) {
		return false
	}
	for key, value := range left {
		if right[key] != value {
			return false
		}
	}
	return true
}

// variantTag reports a problem with the variant's discriminator property and
// returns false, or returns the tag.
func (c *checker) variantTag(union model.Union, variant model.Ref, decl model.Decl) (string, bool) {
	switch typed := decl.Type.(type) {
	case model.Invalid:
		return "", false
	case model.Object:
		return c.objectVariantTag(union, variant, typed)
	}
	c.add(variant.Pos, "union variant %q must be an object", variant.Name)
	return "", false
}

func (c *checker) objectVariantTag(union model.Union, variant model.Ref, object model.Object) (string, bool) {
	index := slices.IndexFunc(object.Fields, func(field model.Field) bool { return field.Name == union.Discriminator })
	if index < 0 {
		c.add(variant.Pos, "union variant %q needs a %q property with a const", variant.Name, union.Discriminator)
		return "", false
	}

	field := object.Fields[index]
	if _, invalid := field.Type.(model.Invalid); invalid {
		return "", false
	}
	literal, isLiteral := field.Type.(model.Literal)
	if !isLiteral || !field.Required || field.Nullable {
		c.add(field.Pos, "discriminator property %q must be a required, non-null const", union.Discriminator)
		return "", false
	}
	return literal.Value, true
}

func (c *checker) checkGeneratedNames() {
	goNames := map[string]bool{}
	tsNames := map[string]bool{}
	for _, decl := range c.spec.Decls {
		if _, invalid := decl.Type.(model.Invalid); invalid {
			continue
		}
		for _, name := range naming.GoTopLevel(decl) {
			if goNames[name] {
				c.add(decl.Pos, "Go name %q is generated twice", name)
			}
			goNames[name] = true
		}
		for _, name := range naming.TSTopLevel(decl, c.spec.ContainsTemporal(decl.Type)) {
			if tsNames[name] {
				c.add(decl.Pos, "TypeScript name %q is generated twice", name)
			}
			tsNames[name] = true
		}
	}
}

func (c *checker) checkArray(array model.Array) {
	if array.MinItems != nil && array.MaxItems != nil && *array.MinItems > *array.MaxItems {
		c.add(array.Pos, "%q is greater than %q", "minItems", "maxItems")
	}
}

func (c *checker) checkPrimitive(primitive model.Primitive) {
	if primitive.MinLength != nil && primitive.MaxLength != nil && *primitive.MinLength > *primitive.MaxLength {
		c.add(primitive.Pos, "%q is greater than %q", "minLength", "maxLength")
	}
	if primitive.Pattern != nil {
		if feature := unsupportedFeature(*primitive.Pattern); feature != "" {
			c.add(primitive.PatternPos, "pattern uses %s, which is not supported", feature)
		}
	}
	c.checkNumberBounds(primitive)
}

func (c *checker) checkNumberBounds(primitive model.Primitive) {
	rules := []struct {
		name  string
		value *model.Number
	}{
		{name: "minimum", value: primitive.Minimum},
		{name: "maximum", value: primitive.Maximum},
		{name: "exclusiveMinimum", value: primitive.ExclusiveMinimum},
		{name: "exclusiveMaximum", value: primitive.ExclusiveMaximum},
	}
	for _, rule := range rules {
		if rule.value == nil {
			continue
		}
		c.checkNumberRule(primitive, rule.name, string(*rule.value))
	}

	if primitive.Minimum != nil && primitive.Maximum != nil {
		lower, lowerOK := parseBig(string(*primitive.Minimum))
		upper, upperOK := parseBig(string(*primitive.Maximum))
		if lowerOK && upperOK && lower.Cmp(upper) > 0 {
			c.add(primitive.Pos, "%q is greater than %q", "minimum", "maximum")
		}
	}
}

func (c *checker) checkNumberRule(primitive model.Primitive, name, literal string) {
	switch primitive.Kind {
	case model.Int32, model.Int64:
		number, ok := parseBig(literal)
		if !ok {
			c.add(primitive.Pos, "%q is outside the range of %s", name, kindName(primitive.Kind))
			return
		}
		if !number.IsInf() && !number.IsInt() {
			c.add(primitive.Pos, "%q must be a whole number on an integer", name)
		}
		if !withinIntegerRange(primitive.Kind, number) {
			c.add(primitive.Pos, "%q is outside the range of %s", name, kindName(primitive.Kind))
		}
	case model.Float64:
		if _, err := strconv.ParseFloat(literal, 64); err != nil {
			c.add(primitive.Pos, "%q is outside the range of %s", name, kindName(primitive.Kind))
		}
	}
}

func parseBig(literal string) (*big.Float, bool) {
	number, ok := new(big.Float).SetPrec(256).SetString(literal)
	return number, ok
}

func withinIntegerRange(kind model.PrimitiveKind, number *big.Float) bool {
	lowest, highest := float64(math.MinInt32), float64(math.MaxInt32)
	if kind == model.Int64 {
		lowest, highest = wire.MinSafeInteger, wire.MaxSafeInteger
	}
	return number.Cmp(big.NewFloat(lowest)) >= 0 && number.Cmp(big.NewFloat(highest)) <= 0
}

func kindName(kind model.PrimitiveKind) string {
	switch kind {
	case model.Int32:
		return "int32"
	case model.Int64:
		return "int64"
	}
	return "double"
}

// requiredObjects lists the objects a declaration holds in properties that are
// required, non-null, and a direct reference.
func (c *checker) requiredObjects(decl model.Decl) []string {
	object, isObject := decl.Type.(model.Object)
	if !isObject {
		return nil
	}
	var targets []string
	for _, field := range object.Fields {
		target, isRef := field.Type.(model.Ref)
		if !isRef || !field.Required || field.Nullable {
			continue
		}
		if targetDecl, found := c.spec.Lookup(target.Name); found {
			if _, isObject := targetDecl.Type.(model.Object); isObject {
				targets = append(targets, target.Name)
			}
		}
	}
	return targets
}

// objectFreeRefs lists the array, map, and union declarations a named array,
// map, or union points at, looking through inline arrays and maps.
func (c *checker) objectFreeRefs(decl model.Decl) []string {
	var names []string
	switch typed := decl.Type.(type) {
	case model.Array:
		names = refNames(typed.Elem)
	case model.Map:
		names = refNames(typed.Value)
	case model.Union:
		for _, variant := range typed.Variants {
			names = append(names, variant.Name)
		}
	default:
		return nil
	}

	var targets []string
	for _, name := range names {
		targetDecl, found := c.spec.Lookup(name)
		if !found {
			continue
		}
		switch targetDecl.Type.(type) {
		case model.Array, model.Map, model.Union:
			targets = append(targets, name)
		}
	}
	return targets
}

func refNames(t model.Type) []string {
	switch typed := t.(type) {
	case model.Ref:
		return []string{typed.Name}
	case model.Array:
		return refNames(typed.Elem)
	case model.Map:
		return refNames(typed.Value)
	}
	return nil
}

// reportCycles reports each loop in the graph once, at the loop's first
// declaration in spec order.
func (c *checker) reportCycles(edges func(model.Decl) []string, format string) {
	reachable := map[string]map[string]bool{}
	for _, decl := range c.spec.Decls {
		reachable[decl.Name] = c.reachableFrom(decl, edges)
	}

	reported := map[string]bool{}
	for _, decl := range c.spec.Decls {
		if !reachable[decl.Name][decl.Name] || reported[decl.Name] {
			continue
		}
		c.add(decl.Pos, format, decl.Name)
		for name := range reachable[decl.Name] {
			if reachable[name][decl.Name] {
				reported[name] = true
			}
		}
	}
}

func (c *checker) reachableFrom(start model.Decl, edges func(model.Decl) []string) map[string]bool {
	reached := map[string]bool{}
	pending := edges(start)
	for len(pending) > 0 {
		name := pending[len(pending)-1]
		pending = pending[:len(pending)-1]
		if reached[name] {
			continue
		}
		reached[name] = true
		if decl, found := c.spec.Lookup(name); found {
			pending = append(pending, edges(decl)...)
		}
	}
	return reached
}
