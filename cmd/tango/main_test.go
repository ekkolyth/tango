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
		{name: "no arguments", args: []string{}, expectedCode: 2, expectedStderr: expectedUsage},
		{name: "unknown command", args: []string{"build"}, expectedCode: 2, expectedStderr: expectedUsage},
		{name: "extra positional argument", args: []string{"generate", "-spec", spec, "-go", goDir, "more"}, expectedCode: 2, expectedStderr: expectedUsage},
		{name: "missing spec", args: []string{"generate"}, expectedCode: 2, expectedStderr: "tango: -spec is required\n"},
		{name: "no output", args: []string{"generate", "-spec", spec}, expectedCode: 2, expectedStderr: "tango: give -go, -ts, or both\n"},
		{name: "both outputs", args: []string{"generate", "-spec", spec, "-go", goDir, "-ts", tsDir}, expectedCode: 0, expectedStderr: ""},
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
