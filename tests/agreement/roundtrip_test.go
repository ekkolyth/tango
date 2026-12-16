package agreement

import (
	"testing"

	"github.com/ekkolyth/tango/internal/model"
)

func TestRoundTrip(t *testing.T) {
	for _, name := range corpusCases(t) {
		samples := loadSamples(t, name)
		if samples == nil {
			continue
		}
		t.Run(name, func(t *testing.T) {
			out := generateCase(t, name)
			sides := map[string][]result{
				"go":  runGo(t, out, samples),
				"bun": runBun(t, name, out, samples),
			}
			for side, results := range sides {
				for index, got := range results {
					expected := samples[index]
					if !expected.Accept {
						continue
					}
					if got.Error != "" {
						t.Errorf("%s: %s: %s", side, expected.Name, got.Error)
						continue
					}
					if !equivalent(out.Spec, model.Ref{Name: expected.Type}, decodeUseNumber(t, expected.JSON), decodeUseNumber(t, got.Encoded)) {
						t.Errorf("%s: %s: encoded %s, sample %s", side, expected.Name, got.Encoded, expected.JSON)
					}
				}
			}
		})
	}
}
