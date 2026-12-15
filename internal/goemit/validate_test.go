package goemit

import (
	"strings"
	"testing"
)

func TestEmitRulesValidates(t *testing.T) {
	source, err := Emit(readCorpus(t, "rules"), "api")
	if err != nil {
		t.Fatal(err)
	}
	collapsed := collapse(string(source))
	for _, line := range []string{
		"func (v Rules) Validate() error",
		"regexp.MustCompile(",
	} {
		if !strings.Contains(collapsed, line) {
			t.Errorf("source is missing %q\n%s", line, source)
		}
	}
}
