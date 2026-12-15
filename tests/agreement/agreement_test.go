package agreement

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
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

const nestedNilRunner = `package main

import (
	"encoding/json"
	"fmt"
	"os"

	"agreementcase/api"
)

func main() {
	values := []any{
		api.Matrix{nil, {"a"}},
		api.Groups{"a": nil},
		api.Grid{Rows: [][]int32{nil}, ByName: map[string]map[string]float64{"a": nil}},
	}
	for _, value := range values {
		encoded, err := json.Marshal(value)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		fmt.Println(string(encoded))
	}
}
`

func TestNestedNilEncoding(t *testing.T) {
	dir := goModuleFor(t, generateCase(t, "named"))
	if err := os.WriteFile(filepath.Join(dir, "main.go"), []byte(nestedNilRunner), 0o644); err != nil {
		t.Fatal(err)
	}
	var stdout, stderr bytes.Buffer
	command := goCommand(dir, "run", ".")
	command.Stdout, command.Stderr = &stdout, &stderr
	if err := command.Run(); err != nil {
		t.Fatalf("go run failed: %v\n%s", err, stderr.String())
	}
	expected := []string{
		`[[],["a"]]`,
		`{"a":[]}`,
		`{"rows":[[]],"byName":{"a":{}}}`,
	}
	got := strings.Split(strings.TrimSpace(stdout.String()), "\n")
	if !reflect.DeepEqual(got, expected) {
		t.Errorf("nested nil encodes as %q, expected %q", got, expected)
	}
}

const nilUnionRunner = `package main

import (
	"encoding/json"
	"fmt"

	"agreementcase/api"
)

func main() {
	values := []any{
		api.Drawing{},
		api.Frame{Shape: api.Circle{Radius: 1}},
		api.Frame{},
	}
	for _, value := range values {
		encoded, err := json.Marshal(value)
		if err != nil {
			fmt.Println("error:", err)
			continue
		}
		fmt.Println(string(encoded))
	}
}
`

func TestNilUnionEncoding(t *testing.T) {
	dir := goModuleFor(t, generateCase(t, "union"))
	if err := os.WriteFile(filepath.Join(dir, "main.go"), []byte(nilUnionRunner), 0o644); err != nil {
		t.Fatal(err)
	}
	var stdout, stderr bytes.Buffer
	command := goCommand(dir, "run", ".")
	command.Stdout, command.Stderr = &stdout, &stderr
	if err := command.Run(); err != nil {
		t.Fatalf("go run failed: %v\n%s", err, stderr.String())
	}
	expected := []string{
		`{"shapes":[]}`,
		`{"shape":{"kind":"circle","radius":1},"backdrop":null}`,
		`error: json: error calling MarshalJSON for type api.Frame: shape: property "shape" is required`,
	}
	got := strings.Split(strings.TrimSpace(stdout.String()), "\n")
	if !reflect.DeepEqual(got, expected) {
		t.Errorf("nil union encodes as %q, expected %q", got, expected)
	}
}
