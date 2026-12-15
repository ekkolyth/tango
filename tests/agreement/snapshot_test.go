package agreement

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func TestSnapshots(t *testing.T) {
	for _, name := range corpusCases(t) {
		t.Run(name, func(t *testing.T) {
			out := generateCase(t, name)
			path := filepath.Join(corpusDir, name, "api.gen.go")
			if *update {
				if err := os.WriteFile(path, out.Go, 0o644); err != nil {
					t.Fatal(err)
				}
				return
			}
			expected, err := os.ReadFile(path)
			if err != nil {
				t.Fatalf("%v; run go test ./tests/agreement/ -run TestSnapshots -update", err)
			}
			if !bytes.Equal(out.Go, expected) {
				t.Errorf("generated Go differs from %s; run go test ./tests/agreement/ -run TestSnapshots -update and review the diff\ngot:\n%s", path, out.Go)
			}
		})
	}
}

func TestGeneratedGoVets(t *testing.T) {
	for _, name := range corpusCases(t) {
		t.Run(name, func(t *testing.T) {
			dir := goModuleFor(t, generateCase(t, name))
			output, err := goCommand(dir, "vet", "./...").CombinedOutput()
			if err != nil {
				t.Fatalf("go vet failed: %v\n%s", err, output)
			}
		})
	}
}
