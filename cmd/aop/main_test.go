package main

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"

	"github.com/AgentOperation/Protocol/check"
)

const traces = "../../traces"

func TestRunExitCodes(t *testing.T) {
	cases := []struct {
		args []string
		exit int
	}{
		{[]string{}, 2},
		{[]string{"bogus"}, 2},
		{[]string{"help"}, 0},
		{[]string{"check"}, 2},
		{[]string{"check", "--format", "xml", traces + "/minimal.jsonl"}, 2},
		{[]string{"check", traces + "/does-not-exist.jsonl"}, 2},
		{[]string{"check", traces + "/minimal.jsonl"}, 0},
		{[]string{"check", traces + "/minimal.jsonl", traces + "/conformant.jsonl"}, 0},
		{[]string{"check", traces + "/violation-law4.jsonl"}, 1},
		{[]string{"check", traces + "/minimal.jsonl", traces + "/violation-law4.jsonl"}, 1},
		{[]string{"check", traces + "/unreadable-parse.jsonl"}, 2},
		{[]string{"check", traces}, 2}, // the directory holds unreadable fixtures
	}
	for _, c := range cases {
		var out, errOut bytes.Buffer
		if got := run(c.args, &out, &errOut); got != c.exit {
			t.Errorf("aop %s: exit %d, want %d\nstdout:\n%s\nstderr:\n%s", strings.Join(c.args, " "), got, c.exit, out.String(), errOut.String())
		}
	}
}

func TestDirectoryExpandsToJSONL(t *testing.T) {
	var out bytes.Buffer
	run([]string{"check", "--format", "json", "--quiet", traces}, &out, &out)
	var rep check.Report
	if err := json.Unmarshal(out.Bytes(), &rep); err != nil {
		t.Fatalf("json output: %v\n%s", err, out.String())
	}
	if len(rep.Files) != 17 {
		t.Errorf("expanded %d files, want 17: %v", len(rep.Files), rep.Files)
	}
	if len(rep.Findings) != 0 {
		t.Error("--quiet must drop findings from json output")
	}
	if rep.Summary.Unreadable != 5 || rep.Summary.ExitCode != 2 {
		t.Errorf("summary %+v", rep.Summary)
	}
}

func TestTextOutputShape(t *testing.T) {
	var out bytes.Buffer
	run([]string{"check", traces + "/over-rejection.jsonl", traces + "/violation-law1.jsonl"}, &out, &out)
	text := out.String()
	for _, want := range []string{"violations\n", "information\n", "[Law 1]", "[over-rejection]", "Law 1 read before write", "FAIL", "result: FAIL (1 violation"} {
		if !strings.Contains(text, want) {
			t.Errorf("text output lacks %q:\n%s", want, text)
		}
	}
	out.Reset()
	run([]string{"check", "--quiet", traces + "/violation-law1.jsonl"}, &out, &out)
	if strings.Contains(out.String(), "seq=") {
		t.Errorf("--quiet must print the summary only:\n%s", out.String())
	}
}
