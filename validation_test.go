package tango

import (
	"errors"
	"testing"
)

func TestValidationErrorMessage(t *testing.T) {
	tests := []struct {
		name     string
		issues   []Issue
		expected string
	}{
		{
			name:     "one issue",
			issues:   []Issue{{Path: "email", Message: "must be at most 255 characters long"}},
			expected: "email: must be at most 255 characters long",
		},
		{
			name: "two issues",
			issues: []Issue{
				{Path: "email", Message: "must be at most 255 characters long"},
				{Path: "age", Message: "must be at least 0"},
			},
			expected: "email: must be at most 255 characters long; age: must be at least 0",
		},
		{
			name:     "empty path",
			issues:   []Issue{{Path: "", Message: "must be a UUID"}},
			expected: "must be a UUID",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			err := &ValidationError{Issues: test.issues}
			if got := err.Error(); got != test.expected {
				t.Errorf("Error() = %q, expected %q", got, test.expected)
			}
		})
	}
}

func TestValidationErrorAs(t *testing.T) {
	var target *ValidationError
	if !errors.As(error(&ValidationError{}), &target) {
		t.Fatal("errors.As did not match *ValidationError")
	}
}
