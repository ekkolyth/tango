package checker

import "testing"

func TestUnsupportedFeature(t *testing.T) {
	tests := []struct {
		pattern  string
		expected string
	}{
		{pattern: `^[a-z]+$`, expected: ""},
		{pattern: `^\d{3}-\d{4}$`, expected: ""},
		{pattern: `(foo|bar)?`, expected: ""},
		{pattern: `(?:ab)+`, expected: ""},
		{pattern: `a.c`, expected: ""},
		{pattern: `\.`, expected: ""},
		{pattern: `[^0-9\w-]`, expected: ""},
		{pattern: `x{2}`, expected: ""},
		{pattern: `x{2,}`, expected: ""},
		{pattern: `x{2,5}`, expected: ""},
		{pattern: `\D\W`, expected: ""},
		{pattern: `^a*$`, expected: ""},
		{pattern: `(a)*`, expected: ""},
		{pattern: `[a-z]{2,5}`, expected: ""},
		{pattern: `\d?`, expected: ""},
		{pattern: `a.*`, expected: ""},
		{pattern: `^\/[^\/]+$`, expected: ""},
		{pattern: `[\-\]]`, expected: ""},
		{pattern: `[a-z-\d]`, expected: ""},
		{pattern: `(ab)+`, expected: ""},
		{pattern: `(?:ab)*`, expected: ""},
		{pattern: `(a+)?`, expected: ""},
		{pattern: `(a|b){2,5}`, expected: ""},
		{pattern: `(\d{3}-){2}`, expected: ""},
		{pattern: `a+b*`, expected: ""},
		{pattern: `(ab){3,}`, expected: ""},

		{pattern: `[]a]`, expected: "an empty character class"},
		{pattern: `[^]a]`, expected: "an empty character class"},

		{pattern: `\-`, expected: "an unsupported escape"},
		{pattern: `\a`, expected: "an unsupported escape"},
		{pattern: `\n`, expected: "an unsupported escape"},
		{pattern: `\t`, expected: "an unsupported escape"},
		{pattern: `\_`, expected: "an unsupported escape"},

		{pattern: `a{,5}`, expected: "invalid syntax"},
		{pattern: `a{`, expected: "invalid syntax"},
		{pattern: `a}`, expected: "invalid syntax"},
		{pattern: `a]`, expected: "invalid syntax"},
		{pattern: `[a[]`, expected: "invalid syntax"},
		{pattern: `[\d-z]`, expected: "invalid syntax"},
		{pattern: `[a-\d]`, expected: "invalid syntax"},
		{pattern: `(`, expected: "invalid syntax"},
		{pattern: `^*`, expected: "invalid syntax"},
		{pattern: `$?`, expected: "invalid syntax"},
		{pattern: `^{2}`, expected: "invalid syntax"},
		{pattern: `a^*`, expected: "invalid syntax"},
		{pattern: `*a`, expected: "invalid syntax"},
		{pattern: `(*a)`, expected: "invalid syntax"},
		{pattern: `(?:+a)`, expected: "invalid syntax"},
		{pattern: `a|*b`, expected: "invalid syntax"},

		{pattern: `(?=x)`, expected: "lookaround"},
		{pattern: `(?!x)`, expected: "lookaround"},
		{pattern: `(?<=x)`, expected: "lookaround"},

		{pattern: `(?<n>x)`, expected: "named groups"},
		{pattern: `(?P<n>x)`, expected: "named groups"},

		{pattern: `\1`, expected: "backreferences"},

		{pattern: `\s`, expected: `\s`},
		{pattern: `\S`, expected: `\s`},

		{pattern: `\b`, expected: "word boundaries"},
		{pattern: `\B`, expected: "word boundaries"},

		{pattern: `(?i)x`, expected: "inline flags"},

		{pattern: `[[:alpha:]]`, expected: "POSIX classes"},

		{pattern: `\p{L}`, expected: "Unicode and hex escapes"},
		{pattern: `é`, expected: "Unicode and hex escapes"},
		{pattern: `\x41`, expected: "Unicode and hex escapes"},

		{pattern: `^(a|a)*$`, expected: "nested repetition"},
		{pattern: `(a+)+`, expected: "nested repetition"},
		{pattern: `(a*)*`, expected: "nested repetition"},
		{pattern: `(?:a+)*`, expected: "nested repetition"},
		{pattern: `(a|b)+`, expected: "nested repetition"},
		{pattern: `(\d{3}-)+`, expected: "nested repetition"},
		{pattern: `((a)+)+`, expected: "nested repetition"},
		{pattern: `(a(b|c))*`, expected: "nested repetition"},
		{pattern: `(a?){2,}`, expected: "nested repetition"},

		{pattern: `x*?`, expected: "lazy quantifiers"},
		{pattern: `x+?`, expected: "lazy quantifiers"},
		{pattern: `x??`, expected: "lazy quantifiers"},
		{pattern: `x{2,5}?`, expected: "lazy quantifiers"},
	}

	for _, test := range tests {
		t.Run(test.pattern, func(t *testing.T) {
			if got := unsupportedFeature(test.pattern); got != test.expected {
				t.Errorf("unsupportedFeature(%q) = %q, expected %q", test.pattern, got, test.expected)
			}
		})
	}
}
