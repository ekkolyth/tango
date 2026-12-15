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
			out := generateCase(t, name)
			sides := map[string][]result{
				"go":  runGo(t, out, samples),
				"bun": runBun(t, name, out, samples),
			}
			for side, results := range sides {
				for index, got := range results {
					want := samples[index]
					if got.Accept == want.Accept {
						if got.Accept && got.Error != "" {
							t.Errorf("%s: %s: %s", side, want.Name, got.Error)
						}
						continue
					}
					if want.Accept {
						t.Errorf("%s: %s: want accept, got reject: %s", side, want.Name, got.Error)
					} else {
						t.Errorf("%s: %s: want reject, got accept", side, want.Name)
					}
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
		api.Drawing{Shapes: []api.Shape{nil}},
		api.Drawing{Shapes: []api.Shape{(*api.Circle)(nil)}},
		api.Drawing{Shapes: []api.Shape{}, Main: (*api.Circle)(nil)},
		api.Frame{Shape: (*api.Square)(nil)},
		api.Frame{Shape: api.Circle{Radius: 1}, Backdrop: (*api.Circle)(nil)},
		api.Drawing{Shapes: []api.Shape{api.Circle{Radius: 1}}, Main: api.Square{Side: 2}},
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
		`error: property "shape" is required`,
		`error: shapes[0]: must not be nil`,
		`error: shapes[0]: must not be nil`,
		`{"shapes":[]}`,
		`error: property "shape" is required`,
		`{"shape":{"kind":"circle","radius":1},"backdrop":null}`,
		`{"shapes":[{"kind":"circle","radius":1}],"main":{"kind":"square","side":2}}`,
	}
	got := strings.Split(strings.TrimSpace(stdout.String()), "\n")
	if len(got) != len(expected) {
		t.Fatalf("nil union encodes as %q, expected %d lines", got, len(expected))
	}
	for index, line := range got {
		if strings.HasPrefix(expected[index], "error: ") {
			if !strings.HasPrefix(line, "error: ") || !strings.Contains(line, strings.TrimPrefix(expected[index], "error: ")) {
				t.Errorf("value %d encodes as %q, expected an error containing %q", index, line, expected[index])
			}
		} else if line != expected[index] {
			t.Errorf("value %d encodes as %q, expected %q", index, line, expected[index])
		}
	}
}

const validationPathsRunner = `package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"

	"agreementcase/api"
	"github.com/ekkolyth/tango"
)

const bad = ` + "`" + `{
	"byName": {"z": {"code": "x"}, "a": {"code": "y"}},
	"nick": "n",
	"grid": [["a"], []],
	"roles": ["admin", "root"],
	"shapes": [{"kind": "circle", "radius": 0}, {"kind": "square", "side": 5}, {"kind": "square", "side": 0}]
}` + "`" + `

func main() {
	var value api.Paths
	if err := json.Unmarshal([]byte(bad), &value); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	var validation *tango.ValidationError
	if !errors.As(value.Validate(), &validation) {
		fmt.Fprintln(os.Stderr, "Validate returned no ValidationError")
		os.Exit(1)
	}
	for _, issue := range validation.Issues {
		fmt.Printf("%s\t%s\n", issue.Path, issue.Message)
	}
}
`

const validationNilRunner = `package main

import (
	"errors"
	"fmt"
	"os"

	"agreementcase/api"
	"github.com/ekkolyth/tango"
)

func print(label string, err error) {
	var validation *tango.ValidationError
	if !errors.As(err, &validation) {
		fmt.Fprintln(os.Stderr, label, "returned no ValidationError")
		os.Exit(1)
	}
	for _, issue := range validation.Issues {
		fmt.Printf("%s\t%s\n", issue.Path, issue.Message)
	}
}

func main() {
	print("Nils", api.Nils{Grid: [][]string{nil}}.Validate())
	print("Tags", api.Tags(nil).Validate())
}
`

func runValidationRunner(t *testing.T, caseName, source string) []string {
	t.Helper()
	dir := goModuleFor(t, generateCase(t, caseName))
	if err := os.WriteFile(filepath.Join(dir, "main.go"), []byte(source), 0o644); err != nil {
		t.Fatal(err)
	}
	var stdout, stderr bytes.Buffer
	command := goCommand(dir, "run", ".")
	command.Stdout, command.Stderr = &stdout, &stderr
	if err := command.Run(); err != nil {
		t.Fatalf("go run failed: %v\n%s", err, stderr.String())
	}
	return strings.Split(strings.TrimSpace(stdout.String()), "\n")
}

func TestValidationPaths(t *testing.T) {
	expected := []string{
		"byName[\"a\"].code\tmust be at least 2 characters long",
		"byName[\"z\"].code\tmust be at least 2 characters long",
		"nick\tmust be at least 2 characters long",
		"grid[1]\tmust have at least 1 items",
		"roles[1]\tmust be one of \"admin\", \"user\"",
		"shapes[0].radius\tmust be at least 1",
		"shapes[2].side\tmust be at least 1",
	}
	got := runValidationRunner(t, "paths", validationPathsRunner)
	if !reflect.DeepEqual(got, expected) {
		t.Errorf("issues are %q, expected %q", got, expected)
	}
}

// a nil slice is sent as [], so it is validated as an empty array
func TestValidationNilSlices(t *testing.T) {
	expected := []string{
		"list\tmust have at least 1 items",
		"grid[0]\tmust have at least 1 items",
		"tags\tmust have at least 1 items",
		"\tmust have at least 1 items",
	}
	got := runValidationRunner(t, "paths", validationNilRunner)
	if !reflect.DeepEqual(got, expected) {
		t.Errorf("issues are %q, expected %q", got, expected)
	}
}
