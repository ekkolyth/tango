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
		t.Run(name, func(t *testing.T) {
			out := generateCase(t, name)
			sides := map[string][]result{
				"go":  runGo(t, out, samples),
				"bun": runBun(t, name, out, samples),
			}
			for side, results := range sides {
				for index, got := range results {
					expected := samples[index]
					if got.Accept == expected.Accept {
						if got.Accept && got.Error != "" {
							t.Errorf("%s: %s: %s", side, expected.Name, got.Error)
						}
						continue
					}
					if expected.Accept {
						t.Errorf("%s: %s: want accept, got reject: %s", side, expected.Name, got.Error)
					} else {
						t.Errorf("%s: %s: want reject, got accept", side, expected.Name)
					}
				}
			}
		})
	}
}

func TestDecodeErrorMessages(t *testing.T) {
	expected := map[string]string{
		"address empty":     `address.city: missing required property "city"`,
		"tags null element": `tags[0]: must not be null`,
		"scores null value": `scores["a"]: must not be null`,
	}
	var samples []sample
	for _, candidate := range loadSamples(t, "basic") {
		if _, wanted := expected[candidate.Name]; wanted {
			samples = append(samples, candidate)
		}
	}
	if len(samples) != len(expected) {
		t.Fatalf("found %d of the %d basic samples", len(samples), len(expected))
	}

	for index, got := range runGo(t, generateCase(t, "basic"), samples) {
		if got.Accept || got.Error != expected[samples[index].Name] {
			t.Errorf("%s: error = %q, expected %q", samples[index].Name, got.Error, expected[samples[index].Name])
		}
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
				var got, expected any
				if err := json.Unmarshal(runGoZero(t, out, zero.Type), &got); err != nil {
					t.Fatalf("%s: runner output is not JSON: %v", zero.Type, err)
				}
				if err := json.Unmarshal(zero.Encoded, &expected); err != nil {
					t.Fatal(err)
				}
				if !reflect.DeepEqual(got, expected) {
					t.Errorf("zero %s encodes as %v, expected %v", zero.Type, got, expected)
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
	"github.com/ekkolyth/tango"
)

func main() {
	values := []any{
		api.Matrix{nil, {"a"}},
		api.Groups{"a": nil},
		api.Grid{Rows: [][]int32{nil}, ByName: map[string]map[string]float64{"a": nil}},
		api.Grid{
			Opt:     [][]string{nil},
			ReqNull: []map[string]string{nil},
			OptNull: tango.NewNullableWithValue(map[string][]bool{"a": nil}),
			Names:   tango.NewNullableWithValue([]string(nil)),
		},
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
		`{"rows":[[]],"byName":{"a":{}},"reqNull":null}`,
		`{"rows":[],"byName":{},"opt":[[]],"reqNull":[{}],"optNull":{"a":[]},"names":[]}`,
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
	"github.com/ekkolyth/tango"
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
		api.Drawing{Shapes: []api.Shape{}, ByName: map[string]api.Shape{"b": nil, "a": nil}},
		api.Drawing{Shapes: []api.Shape{}, ByName: map[string]api.Shape{"a": api.Circle{Radius: 1}}},
		api.Drawing{Shapes: []api.Shape{}, Named: api.Roster{api.Circle{Radius: 1}, nil}},
		api.Frame{Shape: api.Circle{Radius: 1}, Alt: tango.NewNullableWithValue[api.Shape](nil)},
		api.Frame{Shape: api.Circle{Radius: 1}, Alt: tango.NewNullableWithValue[api.Shape](api.Square{Side: 2})},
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
		`error: byName["a"]: must not be nil`,
		`{"shapes":[],"byName":{"a":{"kind":"circle","radius":1}}}`,
		`error: named[1]: must not be nil`,
		`error: alt: must not be nil`,
		`{"shape":{"kind":"circle","radius":1},"backdrop":null,"alt":{"kind":"square","side":2}}`,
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

const dateTimeRangeRunner = `package main

import (
	"encoding/json"
	"fmt"
	"time"

	"agreementcase/api"
	"github.com/ekkolyth/tango"
)

func main() {
	good := time.Date(2024, 1, 15, 10, 30, 0, 0, time.UTC)
	edge := time.Date(9999, 12, 31, 22, 0, 0, 0, time.FixedZone("", 3600))
	// local year in range, UTC year -1
	low := time.Date(0, 1, 1, 0, 0, 0, 0, time.FixedZone("", 3600))
	// local year 9999, UTC year 10000
	high := time.Date(9999, 12, 31, 23, 0, 0, 0, time.FixedZone("", -7200))
	values := []any{
		api.Visit{At: good},
		api.Visit{At: edge},
		api.Visit{At: low},
		api.Visit{At: good, History: []time.Time{good, high}},
		api.Visit{At: good, ByName: map[string]time.Time{"a": good, "b": low}},
		api.Visit{At: good, Last: &high},
		api.Visit{At: good, Seen: tango.NewNullableWithValue(low)},
		api.Visit{At: good, Stamps: []api.Stamp{api.Stamp(good), api.Stamp(low)}},
		api.Timeline{good, low},
		api.Moments{"a": high},
		api.Stamp(high),
		api.Stamp(good),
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

func TestDateTimeEncodeRange(t *testing.T) {
	dir := goModuleFor(t, generateCase(t, "named"))
	if err := os.WriteFile(filepath.Join(dir, "main.go"), []byte(dateTimeRangeRunner), 0o644); err != nil {
		t.Fatal(err)
	}
	var stdout, stderr bytes.Buffer
	command := goCommand(dir, "run", ".")
	command.Stdout, command.Stderr = &stdout, &stderr
	if err := command.Run(); err != nil {
		t.Fatalf("go run failed: %v\n%s", err, stderr.String())
	}
	const low = `date-time "0000-01-01T00:00:00+01:00" is outside the years 0000 to 9999`
	const high = `date-time "9999-12-31T23:00:00-02:00" is outside the years 0000 to 9999`
	expected := []string{
		`{"at":"2024-01-15T10:30:00Z"}`,
		`{"at":"9999-12-31T22:00:00+01:00"}`,
		"error: at: " + low,
		"error: history[1]: " + high,
		`error: byName["b"]: ` + low,
		"error: last: " + high,
		"error: seen: " + low,
		"error: " + low,
		"error: [1]: " + low,
		`error: ["a"]: ` + high,
		"error: " + high,
		`"2024-01-15T10:30:00Z"`,
	}
	got := strings.Split(strings.TrimSpace(stdout.String()), "\n")
	if len(got) != len(expected) {
		t.Fatalf("date-times encode as %q, expected %d lines", got, len(expected))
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

// depth levels deep; the innermost Comment is depth 1
func commentChain(depth int) json.RawMessage {
	return json.RawMessage(strings.Repeat(`{"body":"x","parent":`, depth-1) + `{"body":"x"}` + strings.Repeat(`}`, depth-1))
}

// each group adds an object and an array: 2*groups levels deep, one more when it ends in a leaf
func groupChain(groups int, endsInLeaf bool) json.RawMessage {
	innermost := `{"kind":"group","children":[]}`
	if endsInLeaf {
		innermost = `{"kind":"leaf"}`
		groups++
	}
	return json.RawMessage(strings.Repeat(`{"kind":"group","children":[`, groups-1) + innermost + strings.Repeat(`]}`, groups-1))
}

func TestDepthLimit(t *testing.T) {
	deepUnderExtra := json.RawMessage(`{"id":1,"email":"a@b.co","deletedAt":null,"createdAt":"2024-01-15T10:30:00Z","role":"admin","tags":[],"extra":` +
		strings.Repeat(`[`, 9000) + strings.Repeat(`]`, 9000) + `}`)
	cases := []struct {
		corpus  string
		samples []sample
	}{
		{corpus: "recursive", samples: []sample{
			{Name: "comment at 64", Type: "Comment", Accept: true, JSON: commentChain(64)},
			{Name: "comment at 65", Type: "Comment", Accept: false, JSON: commentChain(65)},
			{Name: "comment at 9000", Type: "Comment", Accept: false, JSON: commentChain(9000)},
			{Name: "node at 64", Type: "Node", Accept: true, JSON: groupChain(32, false)},
			{Name: "node at 65", Type: "Node", Accept: false, JSON: groupChain(32, true)},
			{Name: "node at 4000 groups", Type: "Node", Accept: false, JSON: groupChain(4000, true)},
		}},
		{corpus: "basic", samples: []sample{
			{Name: "deep undeclared property", Type: "User", Accept: true, JSON: deepUnderExtra},
		}},
	}
	for _, testCase := range cases {
		t.Run(testCase.corpus, func(t *testing.T) {
			out := generateCase(t, testCase.corpus)
			sides := map[string][]result{
				"go":  runGo(t, out, testCase.samples),
				"bun": runBun(t, testCase.corpus, out, testCase.samples),
			}
			for side, results := range sides {
				for index, got := range results {
					expected := testCase.samples[index]
					if got.Accept != expected.Accept {
						t.Errorf("%s: %s: want accept=%v, got accept=%v: %s", side, expected.Name, expected.Accept, got.Accept, got.Error)
					}
				}
			}
		})
	}
}
