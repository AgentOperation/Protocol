// Command aop is the reference conformance checker for the Agent Operation
// Protocol. `aop check` replays JSON Lines traces against the six laws.
package main

import (
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/AgentOperation/Protocol/check"
)

const usage = `usage: aop check [--format text|json] [--quiet] <trace.jsonl|dir>...

Replays conformance traces and reports per-action verdicts and a per-law
summary. A directory argument expands to its *.jsonl files.

exit codes: 0 pass, 1 violations, 2 trace could not be read or usage error
`

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		_, _ = fmt.Fprint(stderr, usage)
		return check.ExitUnreadable
	}
	switch args[0] {
	case "check":
		return runCheck(args[1:], stdout, stderr)
	case "help", "-h", "--help":
		_, _ = fmt.Fprint(stdout, usage)
		return check.ExitPass
	}
	_, _ = fmt.Fprintf(stderr, "aop: unknown command %q\n%s", args[0], usage)
	return check.ExitUnreadable
}

func runCheck(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("check", flag.ContinueOnError)
	fs.SetOutput(stderr)
	format := fs.String("format", "text", "output format: text or json")
	quiet := fs.Bool("quiet", false, "summary only")
	if err := fs.Parse(args); err != nil {
		return check.ExitUnreadable
	}
	if *format != "text" && *format != "json" {
		_, _ = fmt.Fprintf(stderr, "aop check: --format must be text or json, got %q\n", *format)
		return check.ExitUnreadable
	}
	files, err := expand(fs.Args())
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "aop check: %v\n", err)
		return check.ExitUnreadable
	}
	if len(files) == 0 {
		_, _ = fmt.Fprint(stderr, "aop check: no trace files given\n"+usage)
		return check.ExitUnreadable
	}
	results := make([]*check.FileResult, 0, len(files))
	for _, f := range files {
		results = append(results, check.CheckFile(f))
	}
	rep := check.Build(results)
	if *format == "json" {
		err = rep.WriteJSON(stdout, *quiet)
	} else {
		err = rep.WriteText(stdout, *quiet)
	}
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "aop check: %v\n", err)
		return check.ExitUnreadable
	}
	return rep.Summary.ExitCode
}

// expand turns directory arguments into their *.jsonl files, sorted.
func expand(args []string) ([]string, error) {
	var files []string
	for _, arg := range args {
		info, err := os.Stat(arg)
		if err != nil {
			return nil, err
		}
		if !info.IsDir() {
			files = append(files, arg)
			continue
		}
		entries, err := os.ReadDir(arg)
		if err != nil {
			return nil, err
		}
		var found []string
		for _, e := range entries {
			if !e.IsDir() && strings.HasSuffix(e.Name(), ".jsonl") {
				found = append(found, filepath.Join(arg, e.Name()))
			}
		}
		sort.Strings(found)
		files = append(files, found...)
	}
	return files, nil
}
