package check

import (
	"os"
	"path/filepath"
	"testing"
)

const tracesDir = "../traces"

// fixtures is the mutation test: every violation fixture must yield exactly
// the finding it is named for, conformant traces none.
var fixtures = []struct {
	name   string
	exit   int
	laws   []string // expected violation laws, in order
	checks []string // expected check names, same order
	infos  int      // expected over-rejections
}{
	{name: "minimal.jsonl", exit: ExitPass},
	{name: "conformant.jsonl", exit: ExitPass},
	{name: "over-rejection.jsonl", exit: ExitPass, infos: 1},
	{name: "conformant-law5-precedence.jsonl", exit: ExitPass},
	{name: "violation-law1.jsonl", exit: ExitViolations, laws: []string{Law1}, checks: []string{"law1.read_before_write"}},
	{name: "violation-law2.jsonl", exit: ExitViolations, laws: []string{Law2}, checks: []string{"field.enum_value"}},
	{name: "violation-law3.jsonl", exit: ExitViolations, laws: []string{Law3}, checks: []string{"graph.acyclic"}},
	{name: "violation-law4.jsonl", exit: ExitViolations, laws: []string{Law4}, checks: []string{"law4.event_emission_required"}},
	{name: "violation-law5.jsonl", exit: ExitViolations, laws: []string{Law5}, checks: []string{"issue.edit"}},
	{name: "violation-law6.jsonl", exit: ExitViolations, laws: []string{Law6}, checks: []string{"transition.declared"}},
	{name: "violation-law5-before-not-found.jsonl", exit: ExitViolations, laws: []string{LawR}, checks: []string{"rejection.check"}},
	{name: "violation-rejection-fields.jsonl", exit: ExitViolations, laws: []string{LawR}, checks: []string{"rejection.structured"}},
	{name: "violation-missing-audit.jsonl", exit: ExitViolations, laws: []string{LawR}, checks: []string{"audit.required"}},
	{name: "violation-event-order.jsonl", exit: ExitViolations, laws: []string{Law4}, checks: []string{"law4.event_order"}},
	{name: "unreadable-parse.jsonl", exit: ExitUnreadable},
	{name: "unreadable-unknown-type.jsonl", exit: ExitUnreadable},
	{name: "unreadable-undeclared-type.jsonl", exit: ExitUnreadable},
	{name: "unreadable-duplicate-seq.jsonl", exit: ExitUnreadable},
	{name: "unreadable-seq-order.jsonl", exit: ExitUnreadable},
}

func TestFixtures(t *testing.T) {
	for _, fx := range fixtures {
		t.Run(fx.name, func(t *testing.T) {
			res := CheckFile(filepath.Join(tracesDir, fx.name))
			rep := Build([]*FileResult{res})
			if rep.Summary.ExitCode != fx.exit {
				t.Fatalf("exit %d, want %d; findings %+v; err %v", rep.Summary.ExitCode, fx.exit, res.Findings, res.Err)
			}
			if fx.exit == ExitUnreadable {
				if res.Err == nil {
					t.Fatal("unreadable fixture produced no error")
				}
				return
			}
			var violations, infos []Finding
			for _, f := range res.Findings {
				if f.Class == ClassViolation {
					violations = append(violations, f)
				} else {
					infos = append(infos, f)
				}
			}
			if len(violations) != len(fx.laws) {
				t.Fatalf("%d violations, want %d: %+v", len(violations), len(fx.laws), violations)
			}
			for i, f := range violations {
				if f.Law != fx.laws[i] || f.Check != fx.checks[i] {
					t.Errorf("violation %d: %s/%s, want %s/%s (%s)", i, f.Law, f.Check, fx.laws[i], fx.checks[i], f.Message)
				}
				if f.Seq == 0 || f.Actor == "" || f.Op == "" || f.Entity == "" || f.Message == "" {
					t.Errorf("violation %d lacks context: %+v", i, f)
				}
			}
			if len(infos) != fx.infos {
				t.Errorf("%d over-rejections, want %d: %+v", len(infos), fx.infos, infos)
			}
			if rep.Summary.OverRejections != fx.infos {
				t.Errorf("summary over_rejections %d, want %d", rep.Summary.OverRejections, fx.infos)
			}
		})
	}
}

// Every trace in traces/ must be covered by the table above.
func TestFixturesCoverTracesDir(t *testing.T) {
	entries, err := os.ReadDir(tracesDir)
	if err != nil {
		t.Fatal(err)
	}
	covered := map[string]bool{}
	for _, fx := range fixtures {
		covered[fx.name] = true
	}
	for _, e := range entries {
		if filepath.Ext(e.Name()) != ".jsonl" {
			continue
		}
		if !covered[e.Name()] {
			t.Errorf("traces/%s is not in the fixture table", e.Name())
		}
	}
}

func TestConformantSummaryCountsEveryLaw(t *testing.T) {
	res := CheckFile(filepath.Join(tracesDir, "conformant.jsonl"))
	if res.Err != nil {
		t.Fatal(res.Err)
	}
	for _, law := range LawOrder {
		if res.Checks[law] == 0 {
			t.Errorf("%s was never evaluated by conformant.jsonl", law)
		}
	}
}
