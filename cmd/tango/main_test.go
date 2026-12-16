package main

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

const expectedUsage = "usage: tango generate -spec <file> [-go <dir>] [-ts <dir>]\n"

func specFile(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "api.yaml")
	source := "openapi: 3.1.0\ncomponents:\n  schemas:\n    Name: {type: string}\n"
	if err := os.WriteFile(path, []byte(source), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestRun(t *testing.T) {
	spec := specFile(t)
	goDir, tsDir := filepath.Join(t.TempDir(), "api"), t.TempDir()
	tests := []struct {
		name           string
		args           []string
		expectedCode   int
		expectedStderr string
	}{
		{"no arguments", []string{}, 2, expectedUsage},
		{"unknown command", []string{"build"}, 2, expectedUsage},
		{"extra positional argument", []string{"generate", "-spec", spec, "-go", goDir, "more"}, 2, expectedUsage},
		{"missing spec", []string{"generate"}, 2, "tango: -spec is required\n"},
		{"no output", []string{"generate", "-spec", spec}, 2, "tango: give -go, -ts, or both\n"},
		{"both outputs", []string{"generate", "-spec", spec, "-go", goDir, "-ts", tsDir}, 0, ""},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			var stderr bytes.Buffer

			code := run(test.args, &stderr)

			if code != test.expectedCode || stderr.String() != test.expectedStderr {
				t.Errorf("run = %d, stderr %q, expected %d and %q", code, stderr.String(), test.expectedCode, test.expectedStderr)
			}
		})
	}
}
