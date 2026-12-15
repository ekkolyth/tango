package agreement

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestSnapshots(t *testing.T) {
	for _, name := range corpusCases(t) {
		t.Run(name, func(t *testing.T) {
			out := generateCase(t, name)
			snapshots := map[string][]byte{"api.gen.go": out.Go, "api.gen.ts": out.TS}
			for file, generated := range snapshots {
				path := filepath.Join(corpusDir, name, file)
				if *update {
					if err := os.WriteFile(path, generated, 0o644); err != nil {
						t.Fatal(err)
					}
					continue
				}
				expected, err := os.ReadFile(path)
				if err != nil {
					t.Fatalf("%v; run go test ./tests/agreement/ -run TestSnapshots -update", err)
				}
				if !bytes.Equal(generated, expected) {
					t.Errorf("generated %s differs from %s; run go test ./tests/agreement/ -run TestSnapshots -update and review the diff\ngot:\n%s", file, path, generated)
				}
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

func TestTypeScriptCompiles(t *testing.T) {
	requireBun(t)
	output, err := exec.Command("bunx", "tsc", "--noEmit", "-p", ".").CombinedOutput()
	if err != nil {
		t.Fatalf("tsc failed: %v\n%s", err, output)
	}
}
