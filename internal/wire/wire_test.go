package wire

import (
	"regexp"
	"testing"
)

func TestPatternsCompile(t *testing.T) {
	for _, pattern := range []string{DateTimePattern, UUIDPattern} {
		if _, err := regexp.Compile(pattern); err != nil {
			t.Errorf("pattern %q does not compile: %v", pattern, err)
		}
	}
}

func TestDateTimePattern(t *testing.T) {
	pattern := regexp.MustCompile(DateTimePattern)
	tests := []struct {
		input    string
		expected bool
	}{
		{"2024-01-15T10:30:00Z", true},
		{"2024-01-15T10:30:00.123456789+02:00", true},
		{"2024-01-15T10:30Z", false},
		{"2024-01-15t10:30:00z", false},
		{"2024-01-15 10:30:00Z", false},
		{"2024-01-15T10:30:00", false},
		{"2024-01-15T23:59:60Z", false},
		{"2024-01-15T10:30:00.1234567890Z", false},
	}
	for _, test := range tests {
		t.Run(test.input, func(t *testing.T) {
			if got := pattern.MatchString(test.input); got != test.expected {
				t.Errorf("match(%q) = %v, expected %v", test.input, got, test.expected)
			}
		})
	}
}
