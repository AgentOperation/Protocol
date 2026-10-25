// Package check replays AOP conformance traces (JSON Lines) against a model
// of the governed graph and reports where the recorded answers differ from
// what the six laws require.
package check

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"strings"
)

// Record types defined by the trace format, section 1.
const (
	TSchema = "schema"
	TGrant  = "grant"
	TRevoke = "revoke"
	TAction = "action"
	TEvent  = "event"
	TAudit  = "audit"
	TNote   = "note"
)

// Operations an action may carry, section 3.3.
const (
	OpRead       = "read"
	OpCreate     = "create"
	OpUpdate     = "update"
	OpDelete     = "delete"
	OpRelate     = "relate"
	OpUnrelate   = "unrelate"
	OpTransition = "transition"
)

// Results an action may carry.
const (
	Accepted = "accepted"
	Rejected = "rejected"
)

// Field types allowed in a schema record.
var fieldTypes = map[string]bool{
	"string": true, "integer": true, "number": true, "boolean": true,
	"enum": true, "entity": true, "list": true,
}

// On-delete policies allowed on a relation.
const (
	OnDeleteDetach   = "detach"
	OnDeleteRestrict = "restrict"
	OnDeleteCascade  = "cascade"
)

// ReadError means the trace could not be replayed (exit code 2).
type ReadError struct {
	File    string `json:"file"`
	Line    int    `json:"line,omitempty"`
	Message string `json:"message"`
}

func (e *ReadError) Error() string {
	if e.Line > 0 {
		return fmt.Sprintf("%s:%d: %s", e.File, e.Line, e.Message)
	}
	return fmt.Sprintf("%s: %s", e.File, e.Message)
}

// Record is one line of a trace, decoded into the struct for its type.
type Record struct {
	Line   int
	Type   string
	Schema *SchemaRecord
	Grant  *GrantRecord // grant and revoke
	Action *Action
	Event  *Event
	Audit  *Audit
}

// SchemaRecord declares one entity type, section 3.1.
type SchemaRecord struct {
	EntityType string                 `json:"entity_type"`
	Fields     map[string]FieldDef    `json:"fields"`
	Relations  map[string]RelationDef `json:"relations"`
	Lifecycle  *Lifecycle             `json:"lifecycle"`
	Requires   map[string]string      `json:"requires"`
}

// FieldDef is one declared field.
type FieldDef struct {
	Type     string   `json:"type"`
	Required bool     `json:"required"`
	Values   []string `json:"values"`
}

// RelationDef is one declared relation.
type RelationDef struct {
	Target   string `json:"target"`
	Acyclic  bool   `json:"acyclic"`
	OnDelete string `json:"on_delete"`
}

// Lifecycle is the declared state machine of an entity type.
type Lifecycle struct {
	Initial     string       `json:"initial"`
	Transitions []Transition `json:"transitions"`
}

// Transition is one declared move in a lifecycle.
type Transition struct {
	From     string `json:"from"`
	To       string `json:"to"`
	Requires string `json:"requires"`
}

// GrantRecord is a grant or revoke, section 3.2.
type GrantRecord struct {
	Seq          int64    `json:"seq"`
	Actor        string   `json:"actor"`
	Capabilities []string `json:"capabilities"`
}

// Action is one request and the system's answer, section 3.3.
type Action struct {
	Seq       int64                      `json:"seq"`
	Actor     string                     `json:"actor"`
	Ctx       string                     `json:"ctx"`
	Op        string                     `json:"op"`
	Entity    string                     `json:"entity"`
	Attrs     map[string]any             `json:"attrs"`
	Changes   map[string]any             `json:"changes"`
	Relation  string                     `json:"relation"`
	Target    string                     `json:"target"`
	To        string                     `json:"to"`
	Result    string                     `json:"result"`
	Rejection map[string]json.RawMessage `json:"rejection"`
	At        string                     `json:"at"`
}

// IsMutation reports whether the op changes the graph.
func (a *Action) IsMutation() bool { return a.Op != OpRead }

// Event is the event emitted for an accepted mutation, section 3.4.
type Event struct {
	ActionSeq int64  `json:"action_seq"`
	Actor     string `json:"actor"`
	Entity    string `json:"entity"`
	Action    string `json:"action"`
	At        string `json:"at"`
}

// Audit is the audit log entry for a governance rejection, section 3.5.
type Audit struct {
	ActionSeq     int64  `json:"action_seq"`
	Actor         string `json:"actor"`
	Entity        string `json:"entity"`
	RejectionType string `json:"rejection_type"`
	Check         string `json:"check"`
	At            string `json:"at"`
}

// EntityType splits an entity id into its declared type; ok is false when
// the id is not of the form <type>:<id>.
func EntityType(id string) (string, bool) {
	i := strings.IndexByte(id, ':')
	if i <= 0 || i == len(id)-1 {
		return "", false
	}
	return id[:i], true
}

// ReadTrace parses a whole trace. The first unreadable line stops parsing.
func ReadTrace(file string, r io.Reader) ([]Record, error) {
	p := &parser{file: file}
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 0, 64*1024), 16*1024*1024)
	for sc.Scan() {
		p.line++
		raw := bytes.TrimSpace(sc.Bytes())
		if len(raw) == 0 {
			continue
		}
		rec, err := p.parse(raw)
		if err != nil {
			return nil, err
		}
		if rec != nil {
			p.recs = append(p.recs, *rec)
		}
	}
	if err := sc.Err(); err != nil {
		return nil, &ReadError{File: file, Line: p.line, Message: err.Error()}
	}
	return p.recs, nil
}

type parser struct {
	file    string
	line    int
	lastSeq int64
	recs    []Record
}

func (p *parser) fail(format string, args ...any) error {
	return &ReadError{File: p.file, Line: p.line, Message: fmt.Sprintf(format, args...)}
}

func decode(raw []byte, v any) error {
	d := json.NewDecoder(bytes.NewReader(raw))
	d.UseNumber()
	return d.Decode(v)
}

func (p *parser) parse(raw []byte) (*Record, error) {
	var head struct {
		T *string `json:"t"`
	}
	if raw[0] != '{' {
		return nil, p.fail("not a JSON object")
	}
	if err := decode(raw, &head); err != nil {
		return nil, p.fail("parse error: %v", err)
	}
	if head.T == nil {
		return nil, p.fail(`record has no "t"`)
	}
	rec := &Record{Line: p.line, Type: *head.T}
	var err error
	switch rec.Type {
	case TSchema:
		rec.Schema, err = p.parseSchema(raw)
	case TGrant, TRevoke:
		rec.Grant, err = p.parseGrant(raw)
	case TAction:
		rec.Action, err = p.parseAction(raw)
	case TEvent:
		rec.Event = &Event{}
		if err = decode(raw, rec.Event); err == nil && rec.Event.ActionSeq <= 0 {
			err = p.fail("event needs a positive action_seq")
		}
	case TAudit:
		rec.Audit = &Audit{}
		if err = decode(raw, rec.Audit); err == nil && rec.Audit.ActionSeq <= 0 {
			err = p.fail("audit needs a positive action_seq")
		}
	case TNote:
		return nil, nil
	default:
		return nil, p.fail("unknown record type %q", rec.Type)
	}
	if err != nil {
		if _, ok := err.(*ReadError); ok {
			return nil, err
		}
		return nil, p.fail("%s: %v", rec.Type, err)
	}
	return rec, nil
}

func (p *parser) parseSchema(raw []byte) (*SchemaRecord, error) {
	s := &SchemaRecord{}
	if err := decode(raw, s); err != nil {
		return nil, err
	}
	if s.EntityType == "" {
		return nil, p.fail("schema needs entity_type")
	}
	for name, f := range s.Fields {
		if !fieldTypes[f.Type] {
			return nil, p.fail("schema %s: field %q has unknown type %q", s.EntityType, name, f.Type)
		}
	}
	for name, r := range s.Relations {
		switch r.OnDelete {
		case "":
			r.OnDelete = OnDeleteDetach
			s.Relations[name] = r
		case OnDeleteDetach, OnDeleteRestrict, OnDeleteCascade:
		default:
			return nil, p.fail("schema %s: relation %q has unknown on_delete %q", s.EntityType, name, r.OnDelete)
		}
		if r.Target == "" {
			return nil, p.fail("schema %s: relation %q has no target", s.EntityType, name)
		}
	}
	if s.Lifecycle != nil {
		for i, t := range s.Lifecycle.Transitions {
			if t.From == "" || t.To == "" {
				return nil, p.fail("schema %s: transition %d needs from and to", s.EntityType, i)
			}
		}
	}
	return s, nil
}

func (p *parser) checkSeq(seq int64) error {
	switch {
	case seq <= 0:
		return p.fail("seq must be a positive integer")
	case seq == p.lastSeq:
		return p.fail("duplicate seq %d", seq)
	case seq < p.lastSeq:
		return p.fail("seq %d is not increasing (previous %d)", seq, p.lastSeq)
	}
	p.lastSeq = seq
	return nil
}

func (p *parser) parseGrant(raw []byte) (*GrantRecord, error) {
	g := &GrantRecord{}
	if err := decode(raw, g); err != nil {
		return nil, err
	}
	if err := p.checkSeq(g.Seq); err != nil {
		return nil, err
	}
	if g.Actor == "" {
		return nil, p.fail("grant/revoke needs an actor")
	}
	return g, nil
}

var ops = map[string]bool{
	OpRead: true, OpCreate: true, OpUpdate: true, OpDelete: true,
	OpRelate: true, OpUnrelate: true, OpTransition: true,
}

func (p *parser) parseAction(raw []byte) (*Action, error) {
	a := &Action{}
	if err := decode(raw, a); err != nil {
		return nil, err
	}
	if err := p.checkSeq(a.Seq); err != nil {
		return nil, err
	}
	for name, v := range map[string]string{"actor": a.Actor, "ctx": a.Ctx, "op": a.Op, "entity": a.Entity, "result": a.Result} {
		if v == "" {
			return nil, p.fail("action %d needs %s", a.Seq, name)
		}
	}
	if !ops[a.Op] {
		return nil, p.fail("action %d: unknown op %q", a.Seq, a.Op)
	}
	if a.Result != Accepted && a.Result != Rejected {
		return nil, p.fail("action %d: result must be accepted or rejected, got %q", a.Seq, a.Result)
	}
	if _, ok := EntityType(a.Entity); !ok {
		return nil, p.fail("action %d: entity %q is not <type>:<id>", a.Seq, a.Entity)
	}
	switch a.Op {
	case OpRelate, OpUnrelate:
		if a.Relation == "" || a.Target == "" {
			return nil, p.fail("action %d: %s needs relation and target", a.Seq, a.Op)
		}
		if _, ok := EntityType(a.Target); !ok {
			return nil, p.fail("action %d: target %q is not <type>:<id>", a.Seq, a.Target)
		}
	case OpTransition:
		if a.To == "" {
			return nil, p.fail("action %d: transition needs to", a.Seq)
		}
	}
	return a, nil
}
