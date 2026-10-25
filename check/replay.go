package check

import (
	"fmt"
	"io"
	"os"
	"sort"
	"strings"
	"time"
)

// Verdict classes.
const (
	ClassViolation     = "violation"
	ClassOverRejection = "over-rejection"
)

// Finding is one reported difference between the trace and the laws.
type Finding struct {
	File          string `json:"file"`
	Line          int    `json:"line"`
	Seq           int64  `json:"seq"`
	Actor         string `json:"actor"`
	Op            string `json:"op"`
	Entity        string `json:"entity"`
	Law           string `json:"law"`
	Class         string `json:"class"`
	Check         string `json:"check,omitempty"`
	RejectionType string `json:"rejection_type,omitempty"`
	Message       string `json:"message"`
}

// FileResult is the outcome of replaying one trace.
type FileResult struct {
	File     string
	Findings []Finding
	Checks   map[string]int // evaluations per law
	Err      *ReadError
}

// CheckFile reads and replays one trace file.
func CheckFile(path string) *FileResult {
	f, err := os.Open(path)
	if err != nil {
		return &FileResult{File: path, Err: &ReadError{File: path, Message: err.Error()}}
	}
	defer func() { _ = f.Close() }()
	return Check(path, f)
}

// Check reads and replays one trace.
func Check(file string, r io.Reader) *FileResult {
	recs, err := ReadTrace(file, r)
	if err != nil {
		return &FileResult{File: file, Err: err.(*ReadError)}
	}
	return Replay(file, recs)
}

type position struct {
	index int
	line  int
}

type replayer struct {
	file    string
	recs    []Record
	m       *Model
	res     *FileResult
	actions map[int64]int        // seq -> record index
	events  map[int64][]position // action_seq -> event positions
	audits  map[int64][]position // action_seq -> audit positions
	next    []int                // index of the next action record after i
	mutated map[int64]bool       // seq -> accepted mutation
}

// Replay runs the records through a fresh model.
func Replay(file string, recs []Record) *FileResult {
	rp := &replayer{
		file: file, recs: recs, m: NewModel(),
		res:     &FileResult{File: file, Checks: map[string]int{}},
		actions: map[int64]int{}, events: map[int64][]position{},
		audits: map[int64][]position{}, mutated: map[int64]bool{},
	}
	rp.index()
	for i, r := range recs {
		switch r.Type {
		case TSchema:
			rp.m.DeclareSchema(r.Schema)
		case TGrant:
			rp.m.Grant(r.Grant.Actor, r.Grant.Capabilities)
		case TRevoke:
			rp.m.Revoke(r.Grant.Actor, r.Grant.Capabilities)
		case TAction:
			if err := rp.action(i, r); err != nil {
				rp.res.Err = err
				return rp.res
			}
		}
	}
	rp.spuriousEvents()
	sort.SliceStable(rp.res.Findings, func(i, j int) bool { return rp.res.Findings[i].Line < rp.res.Findings[j].Line })
	return rp.res
}

func (rp *replayer) index() {
	rp.next = make([]int, len(rp.recs))
	nextAction := len(rp.recs)
	for i := len(rp.recs) - 1; i >= 0; i-- {
		rp.next[i] = nextAction
		r := rp.recs[i]
		switch r.Type {
		case TAction:
			nextAction = i
			rp.actions[r.Action.Seq] = i
		case TEvent:
			rp.events[r.Event.ActionSeq] = append(rp.events[r.Event.ActionSeq], position{i, r.Line})
		case TAudit:
			rp.audits[r.Audit.ActionSeq] = append(rp.audits[r.Audit.ActionSeq], position{i, r.Line})
		}
	}
}

func (rp *replayer) finding(line int, a *Action, law, class, check, format string, args ...any) {
	f := Finding{File: rp.file, Line: line, Law: law, Class: class, Check: check, Message: fmt.Sprintf(format, args...)}
	if a != nil {
		f.Seq, f.Actor, f.Op, f.Entity = a.Seq, a.Actor, a.Op, a.Entity
		if a.Result == Rejected {
			f.RejectionType = a.RejectionType()
		}
	}
	rp.res.Findings = append(rp.res.Findings, f)
}

func (rp *replayer) violation(line int, a *Action, law, check, format string, args ...any) {
	rp.finding(line, a, law, ClassViolation, check, format, args...)
}

func (rp *replayer) action(i int, r Record) *ReadError {
	a := r.Action
	typ, _ := EntityType(a.Entity)
	if rp.m.Schema(typ) == nil {
		return &ReadError{File: rp.file, Line: r.Line, Message: fmt.Sprintf("action %d: no schema declared for entity type %q", a.Seq, typ)}
	}
	expects, evaluated := rp.m.Evaluate(a)
	for _, law := range evaluated {
		rp.res.Checks[law]++
	}
	if a.Result == Accepted {
		for _, e := range expects {
			rp.violation(r.Line, a, e.Law, e.Check, "accepted but %s", e.Message)
		}
		rp.m.Apply(a)
		if a.IsMutation() {
			rp.mutated[a.Seq] = true
			rp.checkEvent(i, r)
		}
		return nil
	}
	rp.checkRejection(i, r, expects)
	return nil
}

// checkEvent enforces Law 4 for one accepted mutation: exactly one event
// with its action_seq, all four fields, between the action and the next one.
func (rp *replayer) checkEvent(i int, r Record) {
	a := r.Action
	rp.res.Checks[Law4]++
	var inWindow, late []position
	for _, p := range rp.events[a.Seq] {
		if p.index > i && p.index < rp.next[i] {
			inWindow = append(inWindow, p)
		} else {
			late = append(late, p)
		}
	}
	switch {
	case len(inWindow) == 0 && len(late) == 0:
		rp.violation(r.Line, a, Law4, "law4.event_emission_required", "accepted %s has no event", a.Op)
		return
	case len(inWindow) == 0:
		rp.violation(r.Line, a, Law4, "law4.event_order",
			"event for seq %d appears at line %d, after a later action; it must precede the next action", a.Seq, late[0].line)
		return
	case len(inWindow) > 1 || len(late) > 0:
		rp.violation(r.Line, a, Law4, "law4.event_once", "%d events carry action_seq %d; exactly one is required", len(inWindow)+len(late), a.Seq)
	}
	ev := rp.recs[inWindow[0].index].Event
	line := inWindow[0].line
	var missing []string
	for name, v := range map[string]string{"actor": ev.Actor, "entity": ev.Entity, "action": ev.Action, "at": ev.At} {
		if v == "" {
			missing = append(missing, name)
		}
	}
	if len(missing) > 0 {
		sort.Strings(missing)
		rp.violation(line, a, Law4, "law4.event_fields", "event for seq %d lacks %s", a.Seq, strings.Join(missing, ", "))
		return
	}
	if ev.Actor != a.Actor || ev.Entity != a.Entity || ev.Action != a.Op {
		rp.violation(line, a, Law4, "law4.event_fields",
			"event for seq %d names %s %s %s; action was %s %s %s", a.Seq, ev.Actor, ev.Action, ev.Entity, a.Actor, a.Op, a.Entity)
	}
	if _, err := time.Parse(time.RFC3339, ev.At); err != nil {
		rp.violation(line, a, Law4, "law4.event_fields", "event for seq %d: at %q is not an RFC 3339 timestamp", a.Seq, ev.At)
	}
}

// checkRejection enforces §5 for one rejected action and classifies it as
// over-rejection or state divergence against what the laws require.
func (rp *replayer) checkRejection(i int, r Record, expects []Expect) {
	a := r.Action
	rp.res.Checks[LawR]++
	rt := a.RejectionType()
	if a.Rejection == nil {
		rp.violation(r.Line, a, LawR, "rejection.structured", "rejected without a rejection object")
	} else if missing := a.MissingRejectionFields(); len(missing) > 0 {
		rp.violation(r.Line, a, LawR, "rejection.structured", "rejection lacks %s", strings.Join(missing, ", "))
	} else if !KnownRejectionType(rt) {
		rp.violation(r.Line, a, LawR, "rejection.type", "unknown rejection_type %q", rt)
	}
	switch {
	case len(expects) == 0:
		rp.finding(r.Line, a, ClassOverRejection, ClassOverRejection, a.RejectionCheck(),
			"laws allow this %s; rejected as %s", a.Op, describeRejection(rt, a.RejectionCheck()))
	case rt != "" && KnownRejectionType(rt) && !anyAccepts(expects, rt):
		e := expects[0]
		rp.violation(r.Line, a, LawR, "rejection.check",
			"state divergence: rejected as %s; laws reject under %s (%s, %s)",
			describeRejection(rt, a.RejectionCheck()), e.Law, e.Check, strings.Join(e.Types, "|"))
	}
	if IsGovernance(rt) {
		rp.checkAudit(i, r)
	}
}

func describeRejection(rt, check string) string {
	if rt == "" {
		rt = "(no type)"
	}
	if check == "" {
		return rt
	}
	return rt + "/" + check
}

// anyAccepts reports whether the recorded rejection type satisfies the laws.
// A precedent reason (AOP §5.5) is the only one that counts when present.
func anyAccepts(expects []Expect, rt string) bool {
	for _, e := range expects {
		if e.Precedent {
			return e.Accepts(rt)
		}
	}
	for _, e := range expects {
		if e.Accepts(rt) {
			return true
		}
	}
	return false
}

func (rp *replayer) checkAudit(i int, r Record) {
	a := r.Action
	for _, p := range rp.audits[a.Seq] {
		if p.index > i && p.index < rp.next[i] {
			au := rp.recs[p.index].Audit
			if (au.Actor != "" && au.Actor != a.Actor) || (au.Entity != "" && au.Entity != a.Entity) {
				rp.violation(p.line, a, LawR, "audit.association",
					"audit for seq %d names %s %s; action was %s %s", a.Seq, au.Actor, au.Entity, a.Actor, a.Entity)
			}
			return
		}
	}
	rp.violation(r.Line, a, LawR, "audit.required",
		"governance rejection (%s) has no audit record before the next action", a.RejectionType())
}

// spuriousEvents reports events whose action_seq is not an accepted mutation.
func (rp *replayer) spuriousEvents() {
	seqs := make([]int64, 0, len(rp.events))
	for seq := range rp.events {
		if !rp.mutated[seq] {
			seqs = append(seqs, seq)
		}
	}
	sort.Slice(seqs, func(i, j int) bool { return seqs[i] < seqs[j] })
	for _, seq := range seqs {
		for _, p := range rp.events[seq] {
			ev := rp.recs[p.index].Event
			f := Finding{File: rp.file, Line: p.line, Seq: seq, Actor: ev.Actor, Op: ev.Action, Entity: ev.Entity,
				Law: Law4, Class: ClassViolation, Check: "law4.event_spurious"}
			if idx, ok := rp.actions[seq]; ok {
				act := rp.recs[idx].Action
				f.Message = fmt.Sprintf("event for seq %d, but that action was a %s %s", seq, act.Result, act.Op)
			} else {
				f.Message = fmt.Sprintf("event for seq %d, but no action carries that seq", seq)
			}
			rp.res.Findings = append(rp.res.Findings, f)
		}
	}
}
