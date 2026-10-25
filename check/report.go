package check

import (
	"encoding/json"
	"fmt"
	"io"
	"sort"
	"strings"
)

// Exit codes.
const (
	ExitPass       = 0
	ExitViolations = 1
	ExitUnreadable = 2
)

// LawSummary is one row of the per-law table.
type LawSummary struct {
	Law        string `json:"law"`
	Title      string `json:"title"`
	Checks     int    `json:"checks"`
	Violations int    `json:"violations"`
	Status     string `json:"status"`
}

// Summary aggregates every file of a run.
type Summary struct {
	Files          int          `json:"files"`
	Laws           []LawSummary `json:"laws"`
	Violations     int          `json:"violations"`
	OverRejections int          `json:"over_rejections"`
	Unreadable     int          `json:"unreadable"`
	Status         string       `json:"status"`
	ExitCode       int          `json:"exit_code"`
}

// Report is the stable output schema of `aop check`.
type Report struct {
	Files    []string     `json:"files"`
	Findings []Finding    `json:"findings"`
	Errors   []*ReadError `json:"errors"`
	Summary  Summary      `json:"summary"`
}

// Build aggregates file results into a report.
func Build(results []*FileResult) Report {
	rep := Report{Findings: []Finding{}, Errors: []*ReadError{}}
	byLaw := map[string]*LawSummary{}
	for _, law := range LawOrder {
		byLaw[law] = &LawSummary{Law: law, Title: LawTitles[law], Status: "PASS"}
	}
	for _, res := range results {
		rep.Files = append(rep.Files, res.File)
		if res.Err != nil {
			rep.Errors = append(rep.Errors, res.Err)
			continue
		}
		for law, n := range res.Checks {
			byLaw[law].Checks += n
		}
		for _, f := range res.Findings {
			rep.Findings = append(rep.Findings, f)
			switch f.Class {
			case ClassViolation:
				rep.Summary.Violations++
				if row := byLaw[f.Law]; row != nil {
					row.Violations++
					row.Status = "FAIL"
				}
			case ClassOverRejection:
				rep.Summary.OverRejections++
			}
		}
	}
	for _, law := range LawOrder {
		rep.Summary.Laws = append(rep.Summary.Laws, *byLaw[law])
	}
	rep.Summary.Files = len(results)
	rep.Summary.Unreadable = len(rep.Errors)
	switch {
	case len(rep.Errors) > 0:
		rep.Summary.Status, rep.Summary.ExitCode = "UNREADABLE", ExitUnreadable
	case rep.Summary.Violations > 0:
		rep.Summary.Status, rep.Summary.ExitCode = "FAIL", ExitViolations
	default:
		rep.Summary.Status, rep.Summary.ExitCode = "PASS", ExitPass
	}
	return rep
}

// WriteJSON renders the report; quiet drops the findings array.
func (r Report) WriteJSON(w io.Writer, quiet bool) error {
	out := r
	if quiet {
		out.Findings = []Finding{}
	}
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(out)
}

// textWriter keeps the first write error so the renderers stay linear.
type textWriter struct {
	w   io.Writer
	err error
}

func (t *textWriter) printf(format string, args ...any) {
	if t.err == nil {
		_, t.err = fmt.Fprintf(t.w, format, args...)
	}
}

// WriteText renders findings (unless quiet) then the per-law summary.
func (r Report) WriteText(out io.Writer, quiet bool) error {
	w := &textWriter{w: out}
	if !quiet {
		r.writeFindings(w)
	}
	for _, e := range r.Errors {
		w.printf("unreadable: %s\n", e.Error())
	}
	if len(r.Errors) > 0 && (!quiet || len(r.Findings) > 0) {
		w.printf("\n")
	}
	r.writeSummary(w)
	return w.err
}

func (r Report) writeFindings(w *textWriter) {
	var violations, infos []Finding
	for _, f := range r.Findings {
		if f.Class == ClassViolation {
			violations = append(violations, f)
		} else {
			infos = append(infos, f)
		}
	}
	if len(violations) > 0 {
		w.printf("violations\n")
		for _, f := range violations {
			w.printf("  %s\n", f.Line1())
		}
		w.printf("\n")
	}
	if len(infos) > 0 {
		w.printf("information\n")
		for _, f := range infos {
			w.printf("  %s\n", f.Line1())
		}
		w.printf("\n")
	}
}

// Line1 is the one-line text form of a finding.
func (f Finding) Line1() string {
	label := f.Law
	if f.Class == ClassOverRejection {
		label = "over-rejection"
	}
	return fmt.Sprintf("%s:%d seq=%d actor=%s op=%s entity=%s [%s] %s",
		f.File, f.Line, f.Seq, f.Actor, f.Op, f.Entity, label, f.Message)
}

func (r Report) writeSummary(w *textWriter) {
	width := 0
	for _, row := range r.Summary.Laws {
		if n := len(row.Law) + 1 + len(row.Title); n > width {
			width = n
		}
	}
	w.printf("%-*s  %6s  %10s  %s\n", width, "law", "checks", "violations", "status")
	for _, row := range r.Summary.Laws {
		w.printf("%-*s  %6d  %10d  %s\n", width, row.Law+" "+row.Title, row.Checks, row.Violations, row.Status)
	}
	w.printf("information: %d over-rejection%s\n", r.Summary.OverRejections, plural(r.Summary.OverRejections))
	files := strings.Join(sortedCopy(r.Files), ", ")
	switch r.Summary.Status {
	case "UNREADABLE":
		w.printf("result: UNREADABLE (%d of %d file%s could not be read)\n", r.Summary.Unreadable, r.Summary.Files, plural(r.Summary.Files))
	case "FAIL":
		w.printf("result: FAIL (%d violation%s in %s)\n", r.Summary.Violations, plural(r.Summary.Violations), files)
	default:
		w.printf("result: PASS (%s)\n", files)
	}
}

func plural(n int) string {
	if n == 1 {
		return ""
	}
	return "s"
}

func sortedCopy(s []string) []string {
	out := append([]string(nil), s...)
	sort.Strings(out)
	return out
}
