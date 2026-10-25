package check

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"
)

// Law labels used in findings and the summary.
const (
	Law1 = "Law 1"
	Law2 = "Law 2"
	Law3 = "Law 3"
	Law4 = "Law 4"
	Law5 = "Law 5"
	Law6 = "Law 6"
	LawR = "§5" // rejection semantics
)

// LawOrder is the summary order.
var LawOrder = []string{Law1, Law2, Law3, Law4, Law5, Law6, LawR}

// LawTitles are the human names in the summary table.
var LawTitles = map[string]string{
	Law1: "read before write",
	Law2: "validate schema",
	Law3: "graph integrity",
	Law4: "emit events",
	Law5: "capabilities",
	Law6: "lifecycle gates",
	LawR: "rejection semantics",
}

// Rejection types of AOP §5.
const (
	RTPermission = "permission"
	RTCapability = "capability"
	RTLifecycle  = "lifecycle_gate"
	RTLaw        = "aop_law"
	RTSchema     = "schema"
	RTNotFound   = "not_found"
	RTConflict   = "conflict"
	RTRateLimit  = "rate_limit"
)

// RejectionFields are the four required fields of a structured rejection.
var RejectionFields = []string{"rejection_type", "check", "required", "actor_had"}

var knownRejectionTypes = map[string]bool{
	RTPermission: true, RTCapability: true, RTLifecycle: true, RTLaw: true,
	RTSchema: true, RTNotFound: true, RTConflict: true, RTRateLimit: true,
}

// IsGovernance reports whether a rejection type needs an audit record.
func IsGovernance(rt string) bool {
	switch rt {
	case RTPermission, RTCapability, RTLifecycle, RTLaw:
		return true
	}
	return false
}

// Expect is one reason the laws require an action to be rejected.
type Expect struct {
	Law     string
	Check   string
	Types   []string // rejection types that satisfy this reason
	Message string
	// Precedent marks a reason that must be the recorded one when several
	// apply: the operation-level capability check of Law 5 (AOP §5.5), so
	// that not_found never reaches an actor who may not read the type.
	Precedent bool
}

// Accepts reports whether the recorded rejection type matches this reason.
func (e Expect) Accepts(rt string) bool {
	for _, t := range e.Types {
		if t == rt {
			return true
		}
	}
	return false
}

type evaluator struct {
	m         *Model
	a         *Action
	expects   []Expect
	evaluated []string
}

func (ev *evaluator) touch(law string) {
	for _, l := range ev.evaluated {
		if l == law {
			return
		}
	}
	ev.evaluated = append(ev.evaluated, law)
}

func (ev *evaluator) reject(law, check string, types []string, format string, args ...any) {
	ev.touch(law)
	ev.expects = append(ev.expects, Expect{Law: law, Check: check, Types: types, Message: fmt.Sprintf(format, args...)})
}

// Evaluate decides what the laws require for an action against the current
// model. It returns every reason for rejection (none means the laws allow
// the action) and the laws that were evaluated, for the summary counts.
func (m *Model) Evaluate(a *Action) (expects []Expect, evaluated []string) {
	ev := &evaluator{m: m, a: a}
	typ, _ := EntityType(a.Entity)
	s := m.Schema(typ)
	if s == nil {
		return nil, nil // caller treats an undeclared type as unreadable
	}
	// AOP §5.5: Law 5 is evaluated before existence. Whatever else fails,
	// an actor without the operation's capability gets the capability
	// rejection, never not_found or a schema detail.
	ev.needCap(Law5, s.Requires[a.Op])
	if n := len(ev.expects); n > 0 {
		ev.expects[n-1].Precedent = true
	}
	e := m.Entity(a.Entity)
	if a.Op == OpCreate {
		ev.touch(Law3)
		if e != nil {
			ev.reject(Law3, "entity.unique", []string{RTConflict}, "%s already exists", a.Entity)
			return ev.expects, ev.evaluated
		}
	} else {
		ev.touch(Law3)
		if e == nil {
			ev.reject(Law3, "entity.exists", []string{RTNotFound}, "%s does not exist", a.Entity)
			return ev.expects, ev.evaluated
		}
	}
	if a.Op != OpRead && a.Op != OpCreate {
		ev.touch(Law1)
		if !m.HasRead(a.Actor, a.Ctx, a.Entity) {
			ev.reject(Law1, "law1.read_before_write", []string{RTLaw},
				"%s did not read %s in ctx %s before %s", a.Actor, a.Entity, a.Ctx, a.Op)
		}
	}
	switch a.Op {
	case OpCreate:
		ev.checkFields(s, a.Attrs, true)
		ev.checkCreateState(s, a.Attrs)
	case OpUpdate:
		ev.checkFields(s, a.Changes, false)
	case OpDelete:
		ev.touch(Law3)
		if res := m.RestrictingEdges(a.Entity); len(res) > 0 {
			ev.reject(Law3, "graph.on_delete_restrict", []string{RTLaw, RTConflict},
				"delete of %s blocked by restrict relation %s", a.Entity, describeEdge(res[0]))
		}
	case OpRelate:
		ev.checkRelate(s, e)
	case OpTransition:
		ev.checkTransition(s, e)
	}
	return ev.expects, ev.evaluated
}

func describeEdge(e Edge) string {
	return fmt.Sprintf("%s -%s-> %s", e.Source, e.Relation, e.Target)
}

func (ev *evaluator) needCap(law, cap string) {
	if cap == "" {
		return
	}
	ev.touch(law)
	if !ev.m.HasCap(ev.a.Actor, cap) {
		types := []string{RTCapability, RTPermission}
		if law == Law6 {
			types = []string{RTLifecycle, RTCapability}
		}
		ev.reject(law, cap, types, "%s lacks capability %s (holds %s)",
			ev.a.Actor, cap, holds(ev.m.Caps(ev.a.Actor)))
	}
}

func holds(caps []string) string {
	if len(caps) == 0 {
		return "nothing"
	}
	return strings.Join(caps, ", ")
}

func (ev *evaluator) checkFields(s *SchemaRecord, values map[string]any, create bool) {
	ev.touch(Law2)
	names := make([]string, 0, len(values))
	for k := range values {
		names = append(names, k)
	}
	sort.Strings(names)
	for _, name := range names {
		v := values[name]
		if create && name == "state" {
			continue
		}
		def, ok := s.Fields[name]
		if !ok {
			ev.reject(Law2, "field.unknown", []string{RTSchema}, "field %q is not declared on %s", name, s.EntityType)
			continue
		}
		if v == nil {
			continue // clears the field on update; absent on create
		}
		if msg := checkValue(def, v); msg != "" {
			check := "field.type_mismatch"
			if def.Type == "enum" {
				check = "field.enum_value"
			}
			ev.reject(Law2, check, []string{RTSchema}, "field %q: %s", name, msg)
		}
	}
	if !create {
		return
	}
	required := make([]string, 0)
	for name, def := range s.Fields {
		if def.Required && values[name] == nil {
			required = append(required, name)
		}
	}
	sort.Strings(required)
	for _, name := range required {
		ev.reject(Law2, "field.required", []string{RTSchema}, "required field %q missing on create", name)
	}
}

// checkValue returns an empty string when v fits the field, else the reason.
func checkValue(def FieldDef, v any) string {
	switch def.Type {
	case "string":
		if _, ok := v.(string); !ok {
			return fmt.Sprintf("expected string, got %s", jsonKind(v))
		}
	case "integer":
		n, ok := v.(json.Number)
		if !ok {
			return fmt.Sprintf("expected integer, got %s", jsonKind(v))
		}
		if _, err := n.Int64(); err != nil {
			return fmt.Sprintf("expected integer, got %s", n.String())
		}
	case "number":
		if _, ok := v.(json.Number); !ok {
			return fmt.Sprintf("expected number, got %s", jsonKind(v))
		}
	case "boolean":
		if _, ok := v.(bool); !ok {
			return fmt.Sprintf("expected boolean, got %s", jsonKind(v))
		}
	case "enum":
		str, ok := v.(string)
		if !ok {
			return fmt.Sprintf("expected one of %s, got %s", strings.Join(def.Values, ", "), jsonKind(v))
		}
		for _, allowed := range def.Values {
			if allowed == str {
				return ""
			}
		}
		return fmt.Sprintf("%q is not one of %s", str, strings.Join(def.Values, ", "))
	case "entity":
		str, ok := v.(string)
		if !ok {
			return fmt.Sprintf("expected entity id, got %s", jsonKind(v))
		}
		if _, ok := EntityType(str); !ok {
			return fmt.Sprintf("expected entity id <type>:<id>, got %q", str)
		}
	case "list":
		if _, ok := v.([]any); !ok {
			return fmt.Sprintf("expected list, got %s", jsonKind(v))
		}
	}
	return ""
}

func jsonKind(v any) string {
	switch x := v.(type) {
	case string:
		return fmt.Sprintf("string %q", x)
	case json.Number:
		return "number " + x.String()
	case bool:
		return fmt.Sprintf("boolean %v", x)
	case []any:
		return "list"
	case map[string]any:
		return "object"
	case nil:
		return "null"
	}
	return fmt.Sprintf("%T", v)
}

func (ev *evaluator) checkCreateState(s *SchemaRecord, attrs map[string]any) {
	v, ok := attrs["state"]
	if !ok || v == nil {
		return
	}
	ev.touch(Law2)
	str, isStr := v.(string)
	if !isStr {
		ev.reject(Law2, "field.type_mismatch", []string{RTSchema}, "state: expected string, got %s", jsonKind(v))
		return
	}
	if s.Lifecycle == nil {
		ev.reject(Law2, "lifecycle.state", []string{RTSchema}, "state %q given but %s has no lifecycle", str, s.EntityType)
		return
	}
	if !declaredState(s.Lifecycle, str) {
		ev.reject(Law2, "lifecycle.state", []string{RTSchema}, "state %q is not declared in the %s lifecycle", str, s.EntityType)
	}
}

func declaredState(lc *Lifecycle, state string) bool {
	if lc.Initial == state {
		return true
	}
	for _, t := range lc.Transitions {
		if t.From == state || t.To == state {
			return true
		}
	}
	return false
}

func (ev *evaluator) checkRelate(s *SchemaRecord, e *Entity) {
	a := ev.a
	ev.touch(Law2)
	def, ok := s.Relations[a.Relation]
	if !ok {
		ev.reject(Law2, "relation.unknown", []string{RTSchema}, "relation %q is not declared on %s", a.Relation, e.Type)
		return
	}
	targetType, _ := EntityType(a.Target)
	if targetType != def.Target {
		ev.reject(Law2, "relation.target_type", []string{RTSchema},
			"relation %q targets %s, got %s", a.Relation, def.Target, a.Target)
	}
	ev.touch(Law3)
	if ev.m.Entity(a.Target) == nil {
		ev.reject(Law3, "graph.relation_target_exists", []string{RTNotFound}, "relation target %s does not exist", a.Target)
		return
	}
	if def.Acyclic && ev.m.WouldCycle(a.Entity, a.Relation, a.Target) {
		ev.reject(Law3, "graph.acyclic", []string{RTLaw},
			"%s -%s-> %s closes a cycle on acyclic relation %q", a.Entity, a.Relation, a.Target, a.Relation)
	}
}

func (ev *evaluator) checkTransition(s *SchemaRecord, e *Entity) {
	a := ev.a
	ev.touch(Law6)
	if s.Lifecycle == nil {
		ev.reject(Law6, "transition.declared", []string{RTLifecycle}, "%s has no lifecycle; every transition is undeclared", e.Type)
		return
	}
	for _, t := range s.Lifecycle.Transitions {
		if t.From == e.State && t.To == a.To {
			ev.needCap(Law6, t.Requires)
			return
		}
	}
	ev.reject(Law6, "transition.declared", []string{RTLifecycle},
		"no declared transition %s -> %s on %s", stateName(e.State), a.To, e.Type)
}

func stateName(s string) string {
	if s == "" {
		return "(none)"
	}
	return s
}

// RejectionType returns the recorded rejection_type, or "" when absent or
// not a string.
func (a *Action) RejectionType() string {
	raw, ok := a.Rejection["rejection_type"]
	if !ok {
		return ""
	}
	var s string
	if json.Unmarshal(raw, &s) != nil {
		return ""
	}
	return s
}

// RejectionCheck returns the recorded check, or "".
func (a *Action) RejectionCheck() string {
	raw, ok := a.Rejection["check"]
	if !ok {
		return ""
	}
	var s string
	if json.Unmarshal(raw, &s) != nil {
		return ""
	}
	return s
}

// MissingRejectionFields lists the §5 fields absent from the rejection.
// A field present with a null value counts as present (actor_had may be null).
func (a *Action) MissingRejectionFields() []string {
	var missing []string
	for _, f := range RejectionFields {
		if _, ok := a.Rejection[f]; !ok {
			missing = append(missing, f)
		}
	}
	return missing
}

// KnownRejectionType reports whether rt is one of the §5 types.
func KnownRejectionType(rt string) bool { return knownRejectionTypes[rt] }
