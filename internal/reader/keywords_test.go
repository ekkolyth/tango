package reader

import (
	"slices"
	"testing"
)

var keywords = []string{
	"$schema", "$id", "$anchor", "$dynamicRef", "$dynamicAnchor", "$vocabulary", "$comment", "$defs", "$ref",
	"allOf", "anyOf", "oneOf", "not", "if", "then", "else", "dependentSchemas",
	"prefixItems", "items", "contains",
	"properties", "patternProperties", "additionalProperties", "propertyNames",
	"unevaluatedItems", "unevaluatedProperties",
	"type", "enum", "const",
	"multipleOf", "maximum", "exclusiveMaximum", "minimum", "exclusiveMinimum",
	"maxLength", "minLength", "pattern",
	"maxItems", "minItems", "uniqueItems", "maxContains", "minContains",
	"maxProperties", "minProperties", "required", "dependentRequired",
	"format",
	"contentEncoding", "contentMediaType", "contentSchema",
	"title", "description", "default", "deprecated", "readOnly", "writeOnly", "examples",
	"discriminator", "xml", "externalDocs", "example", "nullable",
}

func TestReadNeverIgnoresAKeyword(t *testing.T) {
	var accepted []string
	for _, keyword := range keywords {
		if keyword == "type" {
			continue
		}
		_, diagnostics := read(t, schemaDoc("{type: string, "+keyword+": x}"))
		if len(diagnostics) == 0 {
			accepted = append(accepted, keyword)
		}
	}

	slices.Sort(accepted)
	expected := []string{"description", "pattern"}
	if !slices.Equal(accepted, expected) {
		t.Errorf("keywords read without a diagnostic = %v, expected %v", accepted, expected)
	}
}
