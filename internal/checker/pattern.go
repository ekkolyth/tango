package checker

import (
	"regexp"
	"strings"
)

const (
	featureEmptyClass     = "an empty character class"
	featureEscape         = "an unsupported escape"
	featureSyntax         = "invalid syntax"
	featureLookaround     = "lookaround"
	featureNamedGroup     = "named groups"
	featureBackreference  = "backreferences"
	featureWhitespace     = `\s`
	featureWordBoundary   = "word boundaries"
	featureInlineFlags    = "inline flags"
	featurePOSIX          = "POSIX classes"
	featureUnicode        = "Unicode and hex escapes"
	featureLazyQuantifier = "lazy quantifiers"
	featureNestedRepeat   = "nested repetition"
)

// the characters a backslash may precede; what JavaScript's u flag accepts
const escapableSyntax = `^$\.*+?()[]{}|/`

// unsupportedFeature names the first feature in pattern that Go's regexp and
// JavaScript's RegExp with the u flag do not read the same way, or "" when the
// pattern is within the shared subset.
func unsupportedFeature(pattern string) string {
	scan := patternScanner{text: pattern}
	if feature := scan.run(); feature != "" {
		return feature
	}
	if _, err := regexp.Compile("(?s)" + pattern); err != nil {
		return featureSyntax
	}
	return ""
}

type patternScanner struct {
	text string
	pos  int

	// whether the token just read can take a quantifier
	repeatable bool

	// per open group, whether its body so far holds a quantifier or an alternation
	groups []bool

	// whether the group just closed held one, and whether it was the last token
	closedHadRepeat bool
	afterGroup      bool
}

func (s *patternScanner) rest() string { return s.text[s.pos:] }

func (s *patternScanner) run() string {
	for s.pos < len(s.text) {
		var feature string
		followsGroup := s.afterGroup
		s.afterGroup = false
		switch char := s.text[s.pos]; {
		case char >= 0x80:
			return featureUnicode
		case char == '\\':
			feature = s.escape(false)
			s.repeatable = true
		case char == '[':
			feature = s.class()
			s.repeatable = true
		case char == '(':
			feature = s.group()
			s.repeatable = false
		case char == '{':
			if !s.repeatable {
				return featureSyntax
			}
			feature = s.counted(followsGroup)
		case char == ')':
			s.pos++
			s.closeGroup()
			s.repeatable = true
		case char == '*' || char == '+' || char == '?':
			if !s.repeatable {
				return featureSyntax
			}
			s.pos++
			if feature = s.repeated(char != '?', followsGroup); feature == "" {
				feature = s.lazySuffix()
			}
		case char == ']' || char == '}':
			return featureSyntax
		default:
			s.pos++
			s.repeatable = char != '^' && char != '$' && char != '|'
			if char == '|' {
				s.markRepeat()
			}
		}
		if feature != "" {
			return feature
		}
	}
	return ""
}

// escape consumes a backslash sequence. A lone dash is only an escape inside a class.
func (s *patternScanner) escape(inClass bool) string {
	if s.pos+1 >= len(s.text) {
		return featureSyntax
	}
	next := s.text[s.pos+1]
	s.pos += 2
	switch {
	case strings.IndexByte("dwDW", next) >= 0, strings.IndexByte(escapableSyntax, next) >= 0:
		return ""
	case next == '-' && inClass:
		return ""
	case next == 's' || next == 'S':
		return featureWhitespace
	case (next == 'b' || next == 'B') && !inClass:
		return featureWordBoundary
	case next >= '1' && next <= '9':
		return featureBackreference
	case next == 'p' || next == 'P' || next == 'x' || next == 'u':
		return featureUnicode
	}
	return featureEscape
}

func (s *patternScanner) class() string {
	s.pos++
	if strings.HasPrefix(s.rest(), "^") {
		s.pos++
	}
	if strings.HasPrefix(s.rest(), "]") {
		return featureEmptyClass
	}

	// a class escape such as \d cannot be an end of a range
	afterClassEscape := false
	for s.pos < len(s.text) {
		char := s.text[s.pos]
		switch {
		case char >= 0x80:
			return featureUnicode
		case char == ']':
			s.pos++
			return ""
		case char == '[':
			if strings.HasPrefix(s.rest(), "[:") {
				return featurePOSIX
			}
			return featureSyntax
		case char == '\\':
			isClassEscape := s.pos+1 < len(s.text) && strings.IndexByte("dwDW", s.text[s.pos+1]) >= 0
			if feature := s.escape(true); feature != "" {
				return feature
			}
			if isClassEscape && afterRangeDash(s.text, s.pos-2) {
				return featureSyntax
			}
			afterClassEscape = isClassEscape
			continue
		case char == '-' && afterClassEscape && !strings.HasPrefix(s.text[s.pos:], "-]"):
			return featureSyntax
		}
		afterClassEscape = false
		s.pos++
	}
	return featureSyntax
}

// afterRangeDash reports whether the character before index is a dash that
// closes a range, as in a-\d.
func afterRangeDash(text string, index int) bool {
	if index < 2 || text[index-1] != '-' {
		return false
	}
	before := text[index-2]
	return before != '[' && before != '^'
}

func (s *patternScanner) group() string {
	rest := s.rest()
	if !strings.HasPrefix(rest, "(?") {
		s.pos++
		s.groups = append(s.groups, false)
		return ""
	}
	switch {
	case strings.HasPrefix(rest, "(?:"):
		s.pos += len("(?:")
		s.groups = append(s.groups, false)
		return ""
	case strings.HasPrefix(rest, "(?="), strings.HasPrefix(rest, "(?!"),
		strings.HasPrefix(rest, "(?<="), strings.HasPrefix(rest, "(?<!"):
		return featureLookaround
	case strings.HasPrefix(rest, "(?<"), strings.HasPrefix(rest, "(?P"):
		return featureNamedGroup
	}
	return featureInlineFlags
}

// counted consumes {n}, {n,} or {n,m} and any lazy marker after it.
func (s *patternScanner) counted(followsGroup bool) string {
	rest := s.rest()
	end := strings.IndexByte(rest, '}')
	if end < 0 || !countedQuantifier.MatchString(rest[:end+1]) {
		return featureSyntax
	}
	s.pos += end + 1
	if feature := s.repeated(strings.HasSuffix(rest[:end+1], ",}"), followsGroup); feature != "" {
		return feature
	}
	return s.lazySuffix()
}

func (s *patternScanner) markRepeat() {
	if len(s.groups) > 0 {
		s.groups[len(s.groups)-1] = true
	}
}

func (s *patternScanner) closeGroup() {
	if len(s.groups) == 0 {
		return
	}
	last := len(s.groups) - 1
	s.closedHadRepeat = s.groups[last]
	s.groups = s.groups[:last]
	s.afterGroup = true
	if s.closedHadRepeat {
		s.markRepeat()
	}
}

// repeated records a quantifier and refuses an unbounded one on a group whose
// body already repeats or alternates, which backtracks catastrophically in JavaScript
func (s *patternScanner) repeated(unbounded, followsGroup bool) string {
	if unbounded && followsGroup && s.closedHadRepeat {
		return featureNestedRepeat
	}
	s.markRepeat()
	return ""
}

var countedQuantifier = regexp.MustCompile(`^\{\d+(,\d*)?\}$`)

func (s *patternScanner) lazySuffix() string {
	if strings.HasPrefix(s.rest(), "?") {
		return featureLazyQuantifier
	}
	return ""
}
