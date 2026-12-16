package generate

import (
	"fmt"
	"go/token"
	"io"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/ekkolyth/tango/internal/checker"
	"github.com/ekkolyth/tango/internal/diag"
	"github.com/ekkolyth/tango/internal/goemit"
	"github.com/ekkolyth/tango/internal/model"
	"github.com/ekkolyth/tango/internal/reader"
	"github.com/ekkolyth/tango/internal/tsemit"
)

type Options struct {
	SpecPath string
	GoDir    string // empty: no Go output
	TSDir    string // empty: no TypeScript output
}

// Targets picks what Generate emits
type Targets struct {
	GoPackage  string // empty: no Go output
	TypeScript bool
}

type Output struct {
	Spec *model.Spec
	// sorted; when any, nothing was emitted
	Diagnostics diag.List
	Go, TS      []byte
}

// Generate reads, checks and emits one spec in memory
func Generate(file string, data []byte, targets Targets) (Output, error) {
	spec, diagnostics := reader.Read(file, data)
	diagnostics = append(diagnostics, checker.Check(file, spec)...)
	output := Output{Spec: spec, Diagnostics: diagnostics.Sorted()}
	if len(diagnostics) != 0 {
		return output, nil
	}

	var err error
	if targets.GoPackage != "" {
		if output.Go, err = goemit.Emit(spec, targets.GoPackage); err != nil {
			return output, err
		}
	}
	if targets.TypeScript {
		if output.TS, err = tsemit.Emit(spec); err != nil {
			return output, err
		}
	}
	return output, nil
}

// Run returns the process exit code: 0 on success, 1 when the spec is refused,
// 2 on a usage error. Diagnostics and errors go to stderr.
func Run(opts Options, stderr io.Writer) int {
	goPackage := filepath.Base(opts.GoDir)
	if opts.GoDir != "" && (!token.IsIdentifier(goPackage) || token.IsKeyword(goPackage)) {
		fmt.Fprintf(stderr, "tango: -go directory name %q is not a valid Go package name\n", goPackage)
		return 2
	}

	data, err := os.ReadFile(opts.SpecPath)
	if err != nil {
		fmt.Fprintf(stderr, "tango: %v\n", err)
		return 2
	}

	targets := Targets{TypeScript: opts.TSDir != ""}
	if opts.GoDir != "" {
		targets.GoPackage = goPackage
	}
	// both are built before either is written so a failure leaves no partial output
	output, err := Generate(opts.SpecPath, data, targets)
	if err != nil {
		fmt.Fprintf(stderr, "tango: %v\n", err)
		return 1
	}
	if len(output.Diagnostics) != 0 {
		for _, diagnostic := range output.Diagnostics {
			fmt.Fprintln(stderr, diagnostic.String())
		}
		return 1
	}

	baseName := strings.TrimSuffix(filepath.Base(opts.SpecPath), filepath.Ext(opts.SpecPath))
	outputs := map[string][]byte{}
	if opts.GoDir != "" {
		outputs[filepath.Join(opts.GoDir, baseName+".gen.go")] = output.Go
	}
	if opts.TSDir != "" {
		outputs[filepath.Join(opts.TSDir, baseName+".gen.ts")] = output.TS
	}

	return writeAll(outputs, stderr)
}

// every file is written to a temp file before any is renamed into place, so a
// failed write leaves the outputs of the previous run untouched
func writeAll(outputs map[string][]byte, stderr io.Writer) int {
	type staged struct{ temp, path string }
	var pending []staged
	discard := func() {
		for _, file := range pending {
			os.Remove(file.temp)
		}
	}

	paths := slices.Sorted(maps.Keys(outputs))
	for _, path := range paths {
		temp, err := stageFile(path, outputs[path])
		if err != nil {
			discard()
			fmt.Fprintf(stderr, "tango: %v\n", err)
			return 1
		}
		pending = append(pending, staged{temp: temp, path: path})
	}
	for _, file := range pending {
		if err := os.Rename(file.temp, file.path); err != nil {
			discard()
			fmt.Fprintf(stderr, "tango: %v\n", err)
			return 1
		}
	}
	return 0
}

func stageFile(path string, source []byte) (string, error) {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	temp, err := os.CreateTemp(dir, ".tango-*")
	if err != nil {
		return "", err
	}
	if _, err := temp.Write(source); err != nil {
		temp.Close()
		os.Remove(temp.Name())
		return "", err
	}
	if err := temp.Close(); err != nil {
		os.Remove(temp.Name())
		return "", err
	}
	if err := os.Chmod(temp.Name(), 0o644); err != nil {
		os.Remove(temp.Name())
		return "", err
	}
	return temp.Name(), nil
}
