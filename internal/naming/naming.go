package naming

import (
	"strings"
	"unicode"

	"github.com/ekkolyth/tango/internal/model"
)

// GoMethods are the methods generated on every Go type. A property whose Go
// field name equals one of them is refused.
var GoMethods = []string{"Validate", "MarshalJSON", "UnmarshalJSON"}

var initialisms = []string{
	"ACL", "API", "ASCII", "CPU", "CSS", "DNS", "EOF", "GUID", "HTML", "HTTP", "HTTPS",
	"ID", "IP", "JSON", "QPS", "RAM", "RPC", "SLA", "SMTP", "SQL", "SSH", "TCP", "TLS",
	"TTL", "UDP", "UI", "GID", "UID", "UUID", "URI", "URL", "UTF8", "VM", "XML", "XMPP",
	"XSRF", "XSS", "SIP", "RTP", "AMQP", "DB", "TS",
}

func GoField(property string) string {
	var builder strings.Builder
	for _, word := range splitWords(property) {
		builder.WriteString(exportWord(word))
	}
	return builder.String()
}

func GoEnumConst(typeName, value string) string {
	return typeName + GoField(value)
}

func GoUnionMarker(union string) string { return "is" + union }

func GoUnionDecoder(union string) string { return "Unmarshal" + union }

func TSSchema(decl string) string {
	runes := []rune(decl)
	run := 0
	for run < len(runes) && unicode.IsUpper(runes[run]) {
		run++
	}
	lowered := run
	switch {
	case run == 0:
	case run > 1 && run < len(runes) && unicode.IsLower(runes[run]):
		lowered = run - 1
	}
	for i := 0; i < lowered; i++ {
		runes[i] = unicode.ToLower(runes[i])
	}
	return string(runes) + "Schema"
}

func TSInput(decl string) string { return decl + "Input" }

// GoTopLevel lists every exported top-level Go identifier generated for d: its
// type name, an enum's constants, a union's decoder.
func GoTopLevel(d model.Decl) []string {
	names := []string{d.Name}
	switch typed := d.Type.(type) {
	case model.Enum:
		for _, value := range typed.Values {
			names = append(names, GoEnumConst(d.Name, value))
		}
	case model.Union:
		names = append(names, GoUnionDecoder(d.Name))
	}
	return names
}

// TSTopLevel lists every exported TypeScript identifier generated for d.
func TSTopLevel(d model.Decl, hasInput bool) []string {
	names := []string{TSSchema(d.Name), d.Name}
	if hasInput {
		names = append(names, TSInput(d.Name))
	}
	return names
}

func splitWords(text string) []string {
	var words []string
	var current []rune
	flush := func() {
		if len(current) > 0 {
			words = append(words, string(current))
			current = nil
		}
	}
	var previous rune
	for _, char := range text {
		switch {
		case char == '_' || char == '-':
			flush()
		case unicode.IsUpper(char) && (unicode.IsLower(previous) || unicode.IsDigit(previous)):
			flush()
			current = append(current, char)
		default:
			current = append(current, char)
		}
		previous = char
	}
	flush()
	return words
}

func exportWord(word string) string {
	for _, initialism := range initialisms {
		if strings.EqualFold(word, initialism) {
			return initialism
		}
	}
	runes := []rune(word)
	runes[0] = unicode.ToUpper(runes[0])
	return string(runes)
}
