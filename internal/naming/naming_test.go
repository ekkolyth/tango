package naming

import (
	"slices"
	"testing"

	"github.com/ekkolyth/tango/internal/model"
)

func TestGoField(t *testing.T) {
	tests := []struct{ input, expected string }{
		{"id", "ID"},
		{"email", "Email"},
		{"createdAt", "CreatedAt"},
		{"created_at", "CreatedAt"},
		{"userId", "UserID"},
		{"userUrl", "UserURL"},
		{"userURL", "UserURL"},
		{"htmlBody", "HTMLBody"},
		{"x2", "X2"},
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
		{"Status", "draft", "StatusDraft"},
		{"Status", "in-progress", "StatusInProgress"},
		{"Status", "NOT_FOUND", "StatusNOTFOUND"},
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
		{"User", "userSchema"},
		{"HTTPError", "httpErrorSchema"},
		{"ID", "idSchema"},
		{"APIKey", "apiKeySchema"},
		{"A", "aSchema"},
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
			"enum",
			model.Decl{Name: "Status", Type: model.Enum{Values: []string{"draft", "sent"}}},
			[]string{"Status", "StatusDraft", "StatusSent"},
		},
		{
			"union",
			model.Decl{Name: "Shape", Type: model.Union{Discriminator: "kind"}},
			[]string{"Shape", "UnmarshalShape"},
		},
		{
			"object",
			model.Decl{Name: "User", Type: model.Object{}},
			[]string{"User"},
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
