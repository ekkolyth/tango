package naming

import (
	"slices"
	"testing"

	"github.com/ekkolyth/tango/internal/model"
)

func TestGoField(t *testing.T) {
	tests := []struct{ input, expected string }{
		{input: "id", expected: "ID"},
		{input: "email", expected: "Email"},
		{input: "createdAt", expected: "CreatedAt"},
		{input: "created_at", expected: "CreatedAt"},
		{input: "userId", expected: "UserID"},
		{input: "userUrl", expected: "UserURL"},
		{input: "userURL", expected: "UserURL"},
		{input: "htmlBody", expected: "HTMLBody"},
		{input: "x2", expected: "X2"},
	}
	for _, test := range tests {
		t.Run(test.input, func(t *testing.T) {
			if got := GoField(test.input); got != test.expected {
				t.Errorf("GoField(%q) = %q, expected %q", test.input, got, test.expected)
			}
		})
	}
}

func TestGoEnumConst(t *testing.T) {
	tests := []struct{ typeName, value, expected string }{
		{typeName: "Status", value: "draft", expected: "StatusDraft"},
		{typeName: "Status", value: "in-progress", expected: "StatusInProgress"},
		{typeName: "Status", value: "NOT_FOUND", expected: "StatusNOTFOUND"},
	}
	for _, test := range tests {
		t.Run(test.value, func(t *testing.T) {
			if got := GoEnumConst(test.typeName, test.value); got != test.expected {
				t.Errorf("GoEnumConst(%q, %q) = %q, expected %q", test.typeName, test.value, got, test.expected)
			}
		})
	}
}

func TestGoUnionNames(t *testing.T) {
	if got, expected := GoUnionMarker("Shape"), "isShape"; got != expected {
		t.Errorf("GoUnionMarker = %q, expected %q", got, expected)
	}
	if got, expected := GoUnionDecoder("Shape"), "UnmarshalShape"; got != expected {
		t.Errorf("GoUnionDecoder = %q, expected %q", got, expected)
	}
}

func TestTSSchema(t *testing.T) {
	tests := []struct{ input, expected string }{
		{input: "User", expected: "userSchema"},
		{input: "HTTPError", expected: "httpErrorSchema"},
		{input: "ID", expected: "idSchema"},
		{input: "APIKey", expected: "apiKeySchema"},
		{input: "A", expected: "aSchema"},
	}
	for _, test := range tests {
		t.Run(test.input, func(t *testing.T) {
			if got := TSSchema(test.input); got != test.expected {
				t.Errorf("TSSchema(%q) = %q, expected %q", test.input, got, test.expected)
			}
		})
	}
}

func TestTSInput(t *testing.T) {
	if got, expected := TSInput("User"), "UserInput"; got != expected {
		t.Errorf("TSInput = %q, expected %q", got, expected)
	}
}

func TestGoTopLevel(t *testing.T) {
	tests := []struct {
		name     string
		decl     model.Decl
		expected []string
	}{
		{
			name:     "enum",
			decl:     model.Decl{Name: "Status", Type: model.Enum{Values: []string{"draft", "sent"}}},
			expected: []string{"Status", "StatusDraft", "StatusSent"},
		},
		{
			name:     "union",
			decl:     model.Decl{Name: "Shape", Type: model.Union{Discriminator: "kind"}},
			expected: []string{"Shape", "UnmarshalShape"},
		},
		{
			name:     "object",
			decl:     model.Decl{Name: "User", Type: model.Object{}},
			expected: []string{"User"},
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := GoTopLevel(test.decl); !slices.Equal(got, test.expected) {
				t.Errorf("GoTopLevel = %v, expected %v", got, test.expected)
			}
		})
	}
}

func TestTSTopLevel(t *testing.T) {
	decl := model.Decl{Name: "User", Type: model.Object{}}
	if got, expected := TSTopLevel(decl, true), []string{"userSchema", "User", "UserInput"}; !slices.Equal(got, expected) {
		t.Errorf("TSTopLevel(hasInput) = %v, expected %v", got, expected)
	}
	if got, expected := TSTopLevel(decl, false), []string{"userSchema", "User"}; !slices.Equal(got, expected) {
		t.Errorf("TSTopLevel(no input) = %v, expected %v", got, expected)
	}
}
