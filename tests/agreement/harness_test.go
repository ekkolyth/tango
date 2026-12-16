package agreement

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/ekkolyth/tango/internal/generate"
	"github.com/ekkolyth/tango/internal/model"
	"github.com/ekkolyth/tango/internal/naming"
)

var update = flag.Bool("update", false, "rewrite snapshot files")

type caseOutput struct {
	Spec *model.Spec
	Go   []byte
	TS   []byte
}

const corpusDir = "testdata/corpus"

func corpusCases(t *testing.T) []string {
	t.Helper()
	entries, err := os.ReadDir(corpusDir)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, entry := range entries {
		if entry.IsDir() {
			names = append(names, entry.Name())
		}
	}
	slices.Sort(names)
	return names
}

func generateCase(t *testing.T, name string) caseOutput {
	t.Helper()
	path := filepath.Join(corpusDir, name, "spec.yaml")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	generated, err := generate.Generate(path, data, generate.Targets{GoPackage: "api", TypeScript: true})
	if err != nil {
		t.Fatalf("generate.Generate(%s): %v", name, err)
	}
	for _, diagnostic := range generated.Diagnostics {
		t.Errorf("%s", diagnostic)
	}
	if len(generated.Diagnostics) != 0 {
		t.FailNow()
	}
	return caseOutput{Spec: generated.Spec, Go: generated.Go, TS: generated.TS}
}

// throwaway module that depends on this repository through a replace directive
func goModuleFor(t *testing.T, out caseOutput) string {
	t.Helper()
	repoRoot, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	goSum, err := os.ReadFile(filepath.Join(repoRoot, "go.sum"))
	if err != nil {
		t.Fatal(err)
	}
	goMod := "module agreementcase\n\ngo 1.24\n\nrequire github.com/ekkolyth/tango v0.0.0\n\n" +
		"replace github.com/ekkolyth/tango => " + repoRoot + "\n"

	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "api"), 0o755); err != nil {
		t.Fatal(err)
	}
	files := map[string][]byte{
		"go.mod":         []byte(goMod),
		"go.sum":         goSum,
		"api/api.gen.go": out.Go,
	}
	for name, content := range files {
		if err := os.WriteFile(filepath.Join(dir, name), content, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

// -mod=mod keeps go from stopping to ask for a go.mod update
func goCommand(dir string, args ...string) *exec.Cmd {
	command := exec.Command("go", args...)
	command.Dir = dir
	command.Env = append(os.Environ(), "GOFLAGS=-mod=mod")
	return command
}

type sample struct {
	Name   string          `json:"name"`
	Type   string          `json:"type"`
	Accept bool            `json:"accept"`
	JSON   json.RawMessage `json:"json"`
}

type result struct {
	Accept  bool            `json:"accept"`
	Error   string          `json:"error,omitempty"`
	Encoded json.RawMessage `json:"encoded,omitempty"`
}

type zeroCase struct {
	Type    string          `json:"type"`
	Encoded json.RawMessage `json:"encoded"`
}

func loadJSON(t *testing.T, name, file string, into any) bool {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(corpusDir, name, file))
	if os.IsNotExist(err) {
		return false
	}
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(data, into); err != nil {
		t.Fatalf("%s/%s: %v", name, file, err)
	}
	return true
}

// a case with no samples would pass without checking anything
func loadSamples(t *testing.T, name string) []sample {
	t.Helper()
	var samples []sample
	if !loadJSON(t, name, "samples.json", &samples) {
		t.Fatalf("%s: samples.json is missing", name)
	}
	if len(samples) == 0 {
		t.Fatalf("%s: samples.json is empty", name)
	}
	return samples
}

// nil when the case has no zero.json
func loadZeroCases(t *testing.T, name string) []zeroCase {
	t.Helper()
	var cases []zeroCase
	loadJSON(t, name, "zero.json", &cases)
	return cases
}

const runnerHeader = `package main

import (
	"encoding/json"
	"fmt"
	"os"

	"agreementcase/api"
)

type sample struct {
	Type string          ` + "`json:\"type\"`" + `
	JSON json.RawMessage ` + "`json:\"json\"`" + `
}

type result struct {
	Accept  bool            ` + "`json:\"accept\"`" + `
	Error   string          ` + "`json:\"error,omitempty\"`" + `
	Encoded json.RawMessage ` + "`json:\"encoded,omitempty\"`" + `
}

func main() {
	if len(os.Args) == 3 && os.Args[1] == "-zero" {
		encoded, err := zero(os.Args[2])
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		fmt.Println(string(encoded))
		return
	}
	data, err := os.ReadFile(os.Args[1])
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	var samples []sample
	if err := json.Unmarshal(data, &samples); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	results := make([]result, 0, len(samples))
	for _, item := range samples {
		encoded, err := decode(item.Type, item.JSON)
		if err != nil {
			results = append(results, result{Error: err.Error()})
			continue
		}
		results = append(results, result{Accept: true, Encoded: encoded})
	}
	output, err := json.Marshal(results)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	fmt.Println(string(output))
}

func decode(typeName string, raw json.RawMessage) (encoded []byte, err error) {
	switch typeName {
`

func runnerSource(out caseOutput) []byte {
	var decodeCases, zeroCases strings.Builder
	for _, decl := range out.Spec.Decls {
		if _, isUnion := decl.Type.(model.Union); isUnion {
			fmt.Fprintf(&decodeCases, `	case %q:
		var value api.%s
		value, err = api.%s(raw)
		if err == nil {
			if validator, ok := any(value).(interface{ Validate() error }); ok {
				err = validator.Validate()
			}
		}
		if err == nil {
			encoded, err = json.Marshal(value)
		}
`, decl.Name, decl.Name, naming.GoUnionDecoder(decl.Name))
		} else {
			fmt.Fprintf(&decodeCases, `	case %q:
		var value api.%s
		err = json.Unmarshal(raw, &value)
		if err == nil {
			if validator, ok := any(value).(interface{ Validate() error }); ok {
				err = validator.Validate()
			}
		}
		if err == nil {
			encoded, err = json.Marshal(value)
		}
`, decl.Name, decl.Name)
		}
		fmt.Fprintf(&zeroCases, `	case %q:
		var value api.%s
		return json.Marshal(value)
`, decl.Name, decl.Name)
	}
	var source bytes.Buffer
	source.WriteString(runnerHeader)
	source.WriteString(decodeCases.String())
	source.WriteString(`	default:
		err = fmt.Errorf("unknown type %q", typeName)
	}
	return encoded, err
}

func zero(typeName string) ([]byte, error) {
	switch typeName {
`)
	source.WriteString(zeroCases.String())
	source.WriteString(`	}
	return nil, fmt.Errorf("unknown type %q", typeName)
}
`)
	return source.Bytes()
}

func runnerModule(t *testing.T, out caseOutput) string {
	t.Helper()
	dir := goModuleFor(t, out)
	if err := os.WriteFile(filepath.Join(dir, "main.go"), runnerSource(out), 0o644); err != nil {
		t.Fatal(err)
	}
	return dir
}

func runGo(t *testing.T, out caseOutput, samples []sample) []result {
	t.Helper()
	dir := runnerModule(t, out)
	data, err := json.Marshal(samples)
	if err != nil {
		t.Fatal(err)
	}
	samplesPath := filepath.Join(dir, "samples.json")
	if err := os.WriteFile(samplesPath, data, 0o644); err != nil {
		t.Fatal(err)
	}
	var stdout, stderr bytes.Buffer
	command := goCommand(dir, "run", ".", samplesPath)
	command.Stdout, command.Stderr = &stdout, &stderr
	if err := command.Run(); err != nil {
		t.Fatalf("go run failed: %v\n%s", err, stderr.String())
	}
	var results []result
	if err := json.Unmarshal(stdout.Bytes(), &results); err != nil {
		t.Fatalf("runner output is not results: %v\n%s", err, stdout.String())
	}
	if len(results) != len(samples) {
		t.Fatalf("runner returned %d results for %d samples", len(results), len(samples))
	}
	return results
}

// builds the runner once; each call runs the binary for one type
func buildGoZero(t *testing.T, out caseOutput) func(typeName string) json.RawMessage {
	t.Helper()
	dir := runnerModule(t, out)
	binary := filepath.Join(dir, "runner")
	if output, err := goCommand(dir, "build", "-o", binary, ".").CombinedOutput(); err != nil {
		t.Fatalf("go build failed: %v\n%s", err, output)
	}
	return func(typeName string) json.RawMessage {
		t.Helper()
		var stdout, stderr bytes.Buffer
		command := exec.Command(binary, "-zero", typeName)
		command.Stdout, command.Stderr = &stdout, &stderr
		if err := command.Run(); err != nil {
			t.Fatalf("runner -zero %s failed: %v\n%s", typeName, err, stderr.String())
		}
		return bytes.TrimSpace(stdout.Bytes())
	}
}

// the Go and Bun results for a corpus case's samples, computed once for every test that reads them
type caseRun struct {
	once      sync.Once
	completed bool
	out       caseOutput
	goResults []result
	bun       []result
}

var (
	caseRunsLock sync.Mutex
	caseRuns     = map[string]*caseRun{}
)

func runCase(t *testing.T, name string, samples []sample) (caseOutput, []result, []result) {
	t.Helper()
	caseRunsLock.Lock()
	run, found := caseRuns[name]
	if !found {
		run = &caseRun{}
		caseRuns[name] = run
	}
	caseRunsLock.Unlock()

	run.once.Do(func() {
		run.out = generateCase(t, name)
		run.goResults = runGo(t, run.out, samples)
		run.bun = runBun(t, name, samples)
		run.completed = true
	})
	if !run.completed {
		t.Fatalf("%s: the first run of this case failed, see that test's output", name)
	}
	return run.out, run.goResults, run.bun
}

type bunInput struct {
	Module string        `json:"module"`
	Cases  []bunCaseItem `json:"cases"`
}

type bunCaseItem struct {
	Schema string          `json:"schema"`
	JSON   json.RawMessage `json:"json"`
}

func requireBun(t *testing.T) {
	t.Helper()
	if _, err := exec.LookPath("bun"); err != nil {
		t.Fatal(`bun is not on PATH; install it, then run "bun install" in tests/agreement`)
	}
	if _, err := os.Stat("node_modules"); err != nil {
		t.Fatal(`run "bun install" in tests/agreement`)
	}
}

func runBun(t *testing.T, name string, samples []sample) []result {
	t.Helper()
	requireBun(t)
	module, err := filepath.Abs(filepath.Join(corpusDir, name, "api.gen.ts"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(module); err != nil {
		t.Fatalf("%v; run go test ./tests/agreement/ -run TestSnapshots -update", err)
	}
	input := bunInput{Module: module}
	for _, item := range samples {
		input.Cases = append(input.Cases, bunCaseItem{Schema: naming.TSSchema(item.Type), JSON: item.JSON})
	}
	data, err := json.Marshal(input)
	if err != nil {
		t.Fatal(err)
	}
	inputPath := filepath.Join(t.TempDir(), "input.json")
	if err := os.WriteFile(inputPath, data, 0o644); err != nil {
		t.Fatal(err)
	}
	var stdout, stderr bytes.Buffer
	command := exec.Command("bun", "run", "runner.ts", inputPath)
	command.Stdout, command.Stderr = &stdout, &stderr
	if err := command.Run(); err != nil {
		t.Fatalf("bun run runner.ts failed: %v\n%s", err, stderr.String())
	}
	var results []result
	if err := json.Unmarshal(stdout.Bytes(), &results); err != nil {
		t.Fatalf("runner output is not results: %v\n%s", err, stdout.String())
	}
	if len(results) != len(samples) {
		t.Fatalf("runner returned %d results for %d samples", len(results), len(samples))
	}
	return results
}
