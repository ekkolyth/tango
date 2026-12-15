package agreement

import (
	"encoding/json"
	"reflect"
	"testing"
)

func TestAgreement(t *testing.T) {
	for _, name := range corpusCases(t) {
		samples := loadSamples(t, name)
		if samples == nil {
			continue
		}
		t.Run(name, func(t *testing.T) {
			results := runGo(t, generateCase(t, name), samples)
			for index, got := range results {
				want := samples[index]
				if got.Accept == want.Accept {
					continue
				}
				if want.Accept {
					t.Errorf("%s: want accept, got reject: %s", want.Name, got.Error)
				} else {
					t.Errorf("%s: want reject, got accept", want.Name)
				}
			}
		})
	}
}

func TestZeroValues(t *testing.T) {
	for _, name := range corpusCases(t) {
		cases := loadZeroCases(t, name)
		if cases == nil {
			continue
		}
		t.Run(name, func(t *testing.T) {
			out := generateCase(t, name)
			for _, zero := range cases {
				var got, want any
				if err := json.Unmarshal(runGoZero(t, out, zero.Type), &got); err != nil {
					t.Fatalf("%s: runner output is not JSON: %v", zero.Type, err)
				}
				if err := json.Unmarshal(zero.Encoded, &want); err != nil {
					t.Fatal(err)
				}
				if !reflect.DeepEqual(got, want) {
					t.Errorf("zero %s encodes as %v, expected %v", zero.Type, got, want)
				}
			}
		})
	}
}
