package reader

import (
	"regexp"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"go.yaml.in/yaml/v4"

	"github.com/ekkolyth/tango/internal/diag"
	"github.com/ekkolyth/tango/internal/model"
)

var (
	openAPIVersion   = regexp.MustCompile(`^3\.1\.\d+$`)
	declarationName  = regexp.MustCompile(`^[A-Z][A-Za-z0-9]*$`)
	yamlErrorAddress = regexp.MustCompile(`L(\d+)\.C(\d+)`)
)

type reader struct {
	file        string
	diagnostics *diag.List
	// Anchors and aliases are reported once per spec: an alias always has an
	// anchor behind it, so a second line adds nothing.
	reportedAnchor bool
}

// Read never returns a nil Spec. A schema that produced diagnostics appears as
// model.Invalid.
func Read(file string, data []byte) (*model.Spec, diag.List) {
	spec := &model.Spec{}
	var diagnostics diag.List
	r := &reader{file: file, diagnostics: &diagnostics}

	var root yaml.Node
	if err := yaml.Load(data, &root); err != nil {
		line, col := yamlErrorPosition(err.Error())
		diagnostics.Add(file, line, col, "%s", err.Error())
		return spec, diagnostics
	}

	r.readDocument(root.Content[0], spec)
	return spec, diagnostics
}

// spec text as written, escaped only when it holds a character a terminal would act on
func echo(text string) string {
	if utf8.ValidString(text) && !strings.ContainsFunc(text, func(char rune) bool { return !unicode.IsPrint(char) }) {
		return text
	}
	return strconv.Quote(text)
}

func yamlErrorPosition(text string) (line, col int) {
	match := yamlErrorAddress.FindStringSubmatch(text)
	if match == nil {
		return 1, 1
	}
	line, _ = strconv.Atoi(match[1])
	col, _ = strconv.Atoi(match[2])
	return line, col
}

func (r *reader) add(node *yaml.Node, format string, args ...any) {
	r.diagnostics.Add(r.file, node.Line, node.Column, format, args...)
}

func (r *reader) readDocument(top *yaml.Node, spec *model.Spec) {
	if top.Kind != yaml.MappingNode {
		r.add(top, "spec must be a YAML mapping")
		return
	}
	r.checkDuplicateKeys(top)

	version := mappingValue(top, "openapi")
	if version == nil || version.Kind != yaml.ScalarNode {
		r.add(nodeOr(version, top), `missing "openapi"; TanGo reads OpenAPI 3.1 only`)
		return
	}
	if !openAPIVersion.MatchString(version.Value) {
		r.add(version, "OpenAPI %s is not supported; TanGo reads OpenAPI 3.1 only", echo(version.Value))
		return
	}

	components := mappingValue(top, "components")
	if components == nil || components.Kind != yaml.MappingNode {
		r.add(nodeOr(components, top), `missing "components.schemas"; there is nothing to generate`)
		return
	}
	r.checkDuplicateKeys(components)

	schemas := mappingValue(components, "schemas")
	if schemas != nil && (schemas.Anchor != "" || schemas.Kind == yaml.AliasNode) {
		r.add(schemas, "YAML anchors and aliases are not supported")
		return
	}
	if schemas == nil || schemas.Kind != yaml.MappingNode {
		r.add(nodeOr(schemas, components), `missing "components.schemas"; there is nothing to generate`)
		return
	}
	r.checkDuplicateKeys(schemas)

	r.readDeclarations(schemas, spec)
}

func (r *reader) readDeclarations(schemas *yaml.Node, spec *model.Spec) {
	seen := map[string]bool{}
	for i := 0; i+1 < len(schemas.Content); i += 2 {
		key, value := schemas.Content[i], schemas.Content[i+1]
		if seen[key.Value] {
			continue
		}
		seen[key.Value] = true

		if !declarationName.MatchString(key.Value) {
			r.add(key, "schema name %q must be PascalCase: a capital letter, then letters and digits", key.Value)
		}

		decl := model.Decl{Name: key.Value, Pos: model.Pos{Line: key.Line, Col: key.Column}}
		if anchored := firstAnchorOrAlias(key, value); anchored != nil {
			if !r.reportedAnchor {
				r.reportedAnchor = true
				r.add(anchored, "YAML anchors and aliases are not supported")
			}
			decl.Type = model.Invalid{}
		} else {
			result := r.readSchema(value, declaration)
			decl.Type, decl.Doc = result.schemaType, result.doc
		}
		spec.Decls = append(spec.Decls, decl)
	}
}

// true when any repeated scalar key was reported at its repeat; yaml.Node loading keeps duplicates
func (r *reader) checkDuplicateKeys(mapping *yaml.Node) bool {
	found := false
	seen := map[string]bool{}
	for i := 0; i < len(mapping.Content); i += 2 {
		key := mapping.Content[i]
		if key.Kind != yaml.ScalarNode {
			continue
		}
		if seen[key.Value] {
			r.add(key, "duplicate key %q", key.Value)
			found = true
		}
		seen[key.Value] = true
	}
	return found
}

func mappingValue(mapping *yaml.Node, name string) *yaml.Node {
	for i := 0; i+1 < len(mapping.Content); i += 2 {
		if mapping.Content[i].Value == name {
			return mapping.Content[i+1]
		}
	}
	return nil
}

func nodeOr(node, fallback *yaml.Node) *yaml.Node {
	if node == nil {
		return fallback
	}
	return node
}

func firstAnchorOrAlias(nodes ...*yaml.Node) *yaml.Node {
	for _, node := range nodes {
		if node.Anchor != "" || node.Kind == yaml.AliasNode {
			return node
		}
		if found := firstAnchorOrAlias(node.Content...); found != nil {
			return found
		}
	}
	return nil
}
