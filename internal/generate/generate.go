package generate

import (
	"fmt"
	"go/token"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/ekkolyth/tango/internal/checker"
	"github.com/ekkolyth/tango/internal/goemit"
	"github.com/ekkolyth/tango/internal/reader"
	"github.com/ekkolyth/tango/internal/tsemit"
)

type Options struct {
	SpecPath string
	GoDir    string // empty: no Go output
	TSDir    string // empty: no TypeScript output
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

	spec, diagnostics := reader.Read(opts.SpecPath, data)
	diagnostics = append(diagnostics, checker.Check(opts.SpecPath, spec)...)
	if len(diagnostics) != 0 {
		for _, diagnostic := range diagnostics.Sorted() {
			fmt.Fprintln(stderr, diagnostic.String())
		}
		return 1
	}

	// both are built before either is written so a failure leaves no partial output
	baseName := strings.TrimSuffix(filepath.Base(opts.SpecPath), filepath.Ext(opts.SpecPath))
	outputs := map[string][]byte{}
	if opts.GoDir != "" {
		source, err := goemit.Emit(spec, goPackage)
		if err != nil {
			fmt.Fprintf(stderr, "tango: %v\n", err)
			return 1
		}
		outputs[filepath.Join(opts.GoDir, baseName+".gen.go")] = source
	}
	if opts.TSDir != "" {
		source, err := tsemit.Emit(spec)
		if err != nil {
			fmt.Fprintf(stderr, "tango: %v\n", err)
			return 1
		}
		outputs[filepath.Join(opts.TSDir, baseName+".gen.ts")] = source
	}

	for _, path := range sortedKeys(outputs) {
		if err := writeFile(path, outputs[path]); err != nil {
			fmt.Fprintf(stderr, "tango: %v\n", err)
			return 1
		}
	}
	return 0
}

func sortedKeys(outputs map[string][]byte) []string {
	paths := make([]string, 0, len(outputs))
	for path := range outputs {
		paths = append(paths, path)
	}
	slices.Sort(paths)
	return paths
}

// rename keeps a failed write from leaving a half-written generated file
func writeFile(path string, source []byte) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	temp, err := os.CreateTemp(dir, ".tango-*")
	if err != nil {
		return err
	}
	defer os.Remove(temp.Name())
	if _, err := temp.Write(source); err != nil {
		temp.Close()
		return err
	}
	if err := temp.Close(); err != nil {
		return err
	}
	if err := os.Chmod(temp.Name(), 0o644); err != nil {
		return err
	}
	return os.Rename(temp.Name(), path)
}
