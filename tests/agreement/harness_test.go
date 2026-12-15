package agreement

import (
	"flag"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"testing"

	"github.com/ekkolyth/tango/internal/checker"
	"github.com/ekkolyth/tango/internal/goemit"
	"github.com/ekkolyth/tango/internal/model"
	"github.com/ekkolyth/tango/internal/reader"
)

var update = flag.Bool("update", false, "rewrite snapshot files")

type caseOutput struct {
	Spec *model.Spec
	Go   []byte
	TS   []byte // nil until Task 11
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
	spec, diagnostics := reader.Read(path, data)
	diagnostics = append(diagnostics, checker.Check(path, spec)...)
	for _, diagnostic := range diagnostics.Sorted() {
		t.Errorf("%s", diagnostic)
	}
	if len(diagnostics) != 0 {
		t.FailNow()
	}
	source, err := goemit.Emit(spec, "api")
	if err != nil {
		t.Fatalf("goemit.Emit(%s): %v", name, err)
	}
	return caseOutput{Spec: spec, Go: source}
}

// goModuleFor writes the generated Go into a throwaway module that depends on
// this repository through a replace directive.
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

// goCommand builds a go invocation for a module made by goModuleFor. -mod=mod
// keeps go from stopping to ask for a go.mod update.
func goCommand(dir string, args ...string) *exec.Cmd {
	command := exec.Command("go", args...)
	command.Dir = dir
	command.Env = append(os.Environ(), "GOFLAGS=-mod=mod")
	return command
}
