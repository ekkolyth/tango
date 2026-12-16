package wire

import (
	"regexp"
	"testing"
)

func TestPatternsCompile(t *testing.T) {
	for _, pattern := range []string{DatePattern, DateTimePattern, UUIDPattern} {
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
		{input: "2024-01-15T10:30:00Z", expected: true},
		{input: "2024-01-15T10:30:00.123456789+02:00", expected: true},
		{input: "2024-01-15T10:30Z", expected: false},
		{input: "2024-01-15t10:30:00z", expected: false},
		{input: "2024-01-15 10:30:00Z", expected: false},
		{input: "2024-01-15T10:30:00", expected: false},
		{input: "2024-01-15T23:59:60Z", expected: false},
		{input: "2024-01-15T10:30:00.1234567890Z", expected: false},
	}
	for _, test := range tests {
		t.Run(test.input, func(t *testing.T) {
			if got := pattern.MatchString(test.input); got != test.expected {
				t.Errorf("match(%q) = %v, expected %v", test.input, got, test.expected)
			}
		})
	}
}

func TestMaxDepth(t *testing.T) {
	if MaxDepth != 64 {
		t.Errorf("MaxDepth = %d, expected 64", MaxDepth)
	}
}
