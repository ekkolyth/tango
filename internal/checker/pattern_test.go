package checker

import "testing"

func TestUnsupportedFeature(t *testing.T) {
	tests := []struct {
		pattern  string
		expected string
	}{
		{`^[a-z]+$`, ""},
		{`^\d{3}-\d{4}$`, ""},
		{`(foo|bar)?`, ""},
		{`(?:ab)+`, ""},
		{`a.c`, ""},
		{`\.`, ""},
		{`[^0-9\w-]`, ""},
		{`x{2}`, ""},
		{`x{2,}`, ""},
		{`x{2,5}`, ""},
		{`\D\W`, ""},
		{`^a*$`, ""},
		{`(a)*`, ""},
		{`[a-z]{2,5}`, ""},
		{`\d?`, ""},
		{`a.*`, ""},
		{`^\/[^\/]+$`, ""},
		{`[\-\]]`, ""},

		{`[]a]`, "an empty character class"},
		{`[^]a]`, "an empty character class"},

		{`\-`, "an unsupported escape"},
		{`\a`, "an unsupported escape"},
		{`\n`, "an unsupported escape"},
		{`\t`, "an unsupported escape"},
		{`\_`, "an unsupported escape"},

		{`a{,5}`, "invalid syntax"},
		{`a{`, "invalid syntax"},
		{`a}`, "invalid syntax"},
		{`a]`, "invalid syntax"},
		{`[a[]`, "invalid syntax"},
		{`[\d-z]`, "invalid syntax"},
		{`(`, "invalid syntax"},
		{`^*`, "invalid syntax"},
		{`$?`, "invalid syntax"},
		{`^{2}`, "invalid syntax"},
		{`a^*`, "invalid syntax"},
		{`*a`, "invalid syntax"},
		{`(*a)`, "invalid syntax"},
		{`(?:+a)`, "invalid syntax"},
		{`a|*b`, "invalid syntax"},

		{`(?=x)`, "lookaround"},
		{`(?!x)`, "lookaround"},
		{`(?<=x)`, "lookaround"},

		{`(?<n>x)`, "named groups"},
		{`(?P<n>x)`, "named groups"},

		{`\1`, "backreferences"},

		{`\s`, `\s`},
		{`\S`, `\s`},

		{`\b`, "word boundaries"},
		{`\B`, "word boundaries"},

		{`(?i)x`, "inline flags"},

		{`[[:alpha:]]`, "POSIX classes"},

		{`\p{L}`, "Unicode and hex escapes"},
		{`é`, "Unicode and hex escapes"},
		{`\x41`, "Unicode and hex escapes"},

		{`x*?`, "lazy quantifiers"},
		{`x+?`, "lazy quantifiers"},
		{`x??`, "lazy quantifiers"},
		{`x{2,5}?`, "lazy quantifiers"},
	}

	for _, test := range tests {
		t.Run(test.pattern, func(t *testing.T) {
			if got := unsupportedFeature(test.pattern); got != test.expected {
				t.Errorf("unsupportedFeature(%q) = %q, expected %q", test.pattern, got, test.expected)
			}
		})
	}
}
