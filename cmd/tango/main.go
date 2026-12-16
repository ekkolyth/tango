package main

import (
	"flag"
	"fmt"
	"io"
	"os"

	"github.com/ekkolyth/tango/internal/generate"
)

const usage = "usage: tango generate -spec <file> [-go <dir>] [-ts <dir>]"

func main() {
	os.Exit(run(os.Args[1:], os.Stderr))
}

func run(args []string, stderr io.Writer) int {
	if len(args) == 0 || args[0] != "generate" {
		fmt.Fprintln(stderr, usage)
		return 2
	}

	flags := flag.NewFlagSet("generate", flag.ContinueOnError)
	flags.SetOutput(stderr)
	flags.Usage = func() {}
	var opts generate.Options
	flags.StringVar(&opts.SpecPath, "spec", "", "")
	flags.StringVar(&opts.GoDir, "go", "", "")
	flags.StringVar(&opts.TSDir, "ts", "", "")
	if err := flags.Parse(args[1:]); err != nil {
		fmt.Fprintln(stderr, usage)
		return 2
	}
	if flags.NArg() != 0 {
		fmt.Fprintln(stderr, usage)
		return 2
	}
	if opts.SpecPath == "" {
		fmt.Fprintln(stderr, "tango: -spec is required")
		return 2
	}
	if opts.GoDir == "" && opts.TSDir == "" {
		fmt.Fprintln(stderr, "tango: give -go, -ts, or both")
		return 2
	}
	return generate.Run(opts, stderr)
}
