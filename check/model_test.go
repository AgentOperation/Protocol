package check

import (
	"strings"
	"testing"
)

const testSchema = `
{"t":"schema","entity_type":"user","fields":{"name":{"type":"string"}},"requires":{"read":"user.read","create":"user.create","delete":"user.delete"}}
{"t":"schema","entity_type":"task","fields":{"title":{"type":"string"}},"requires":{"read":"task.read","create":"task.create"}}
{"t":"schema","entity_type":"issue","fields":{"title":{"type":"string","required":true},"points":{"type":"integer"}},"relations":{"blocks":{"target":"issue","acyclic":true},"owner":{"target":"user","on_delete":"restrict"},"subtasks":{"target":"task","on_delete":"cascade"}},"lifecycle":{"initial":"draft","transitions":[{"from":"draft","to":"review","requires":"issue.submit"}]},"requires":{"read":"issue.read","create":"issue.create","update":"issue.edit","delete":"issue.delete","relate":"issue.edit","unrelate":"issue.edit"}}
`

func newTestModel(t *testing.T) *Model {
	t.Helper()
	recs, err := ReadTrace("schema", strings.NewReader(testSchema))
	if err != nil {
		t.Fatal(err)
	}
	m := NewModel()
	for _, r := range recs {
		m.DeclareSchema(r.Schema)
	}
	return m
}

func create(m *Model, ids ...string) {
	for _, id := range ids {
		m.Create(id, map[string]any{"title": "t"})
	}
}

func TestWouldCycle(t *testing.T) {
	m := newTestModel(t)
	create(m, "issue:1", "issue:2", "issue:3")
	m.Relate("issue:1", "blocks", "issue:2")
	m.Relate("issue:2", "blocks", "issue:3")
	if !m.WouldCycle("issue:3", "blocks", "issue:1") {
		t.Error("3 -> 1 must close the cycle 1 -> 2 -> 3 -> 1")
	}
	if !m.WouldCycle("issue:2", "blocks", "issue:1") {
		t.Error("2 -> 1 must close the cycle 1 -> 2 -> 1")
	}
	if m.WouldCycle("issue:1", "blocks", "issue:3") {
		t.Error("1 -> 3 is a shortcut, not a cycle")
	}
	if !m.WouldCycle("issue:1", "blocks", "issue:1") {
		t.Error("a self relation is a cycle")
	}
	if m.WouldCycle("issue:3", "subtasks", "issue:1") {
		t.Error("cycles are per relation name")
	}
}

func TestDeleteCascadeAndDetach(t *testing.T) {
	m := newTestModel(t)
	create(m, "issue:1", "issue:2", "task:1", "task:2")
	m.Relate("issue:1", "subtasks", "task:1")
	m.Relate("issue:1", "subtasks", "task:2")
	m.Relate("issue:1", "blocks", "issue:2")
	m.Relate("issue:2", "blocks", "issue:1")
	deleted := m.Delete("issue:1")
	want := "issue:1 task:1 task:2"
	if got := strings.Join(deleted, " "); got != want {
		t.Errorf("deleted %q, want %q", got, want)
	}
	for _, id := range []string{"issue:1", "task:1", "task:2"} {
		if m.Entity(id) != nil {
			t.Errorf("%s survived the cascade", id)
		}
	}
	if m.Entity("issue:2") == nil {
		t.Error("detach must not delete issue:2")
	}
	if len(m.Edges("issue:2")) != 0 {
		t.Errorf("edges touching issue:1 must be detached, got %v", m.Edges("issue:2"))
	}
}

func TestDeleteRestrict(t *testing.T) {
	m := newTestModel(t)
	create(m, "issue:1", "user:jad")
	m.Relate("issue:1", "owner", "user:jad")
	if len(m.RestrictingEdges("issue:1")) != 1 {
		t.Error("restrict relation from the source must block delete")
	}
	if len(m.RestrictingEdges("user:jad")) != 1 {
		t.Error("restrict relation to the target must block delete")
	}
	m.Grant("user:jad", []string{"issue.delete", "issue.read"})
	m.MarkRead("user:jad", "op-1", "issue:1")
	expects, _ := m.Evaluate(&Action{Seq: 1, Actor: "user:jad", Ctx: "op-1", Op: OpDelete, Entity: "issue:1", Result: Accepted})
	if len(expects) != 1 || expects[0].Law != Law3 || expects[0].Check != "graph.on_delete_restrict" {
		t.Fatalf("expected a Law 3 restrict rejection, got %+v", expects)
	}
	m.Unrelate("issue:1", "owner", "user:jad")
	expects, _ = m.Evaluate(&Action{Seq: 2, Actor: "user:jad", Ctx: "op-1", Op: OpDelete, Entity: "issue:1", Result: Accepted})
	if len(expects) != 0 {
		t.Errorf("after unrelate the delete must be allowed, got %+v", expects)
	}
}

func TestReadScopedToActorAndCtx(t *testing.T) {
	m := newTestModel(t)
	create(m, "issue:1")
	m.Grant("user:jad", []string{"issue.edit"})
	m.Grant("agent:planner", []string{"issue.edit"})
	m.MarkRead("user:jad", "op-1", "issue:1")
	cases := []struct {
		actor, ctx string
		allowed    bool
	}{
		{"user:jad", "op-1", true},
		{"user:jad", "op-2", false},
		{"agent:planner", "op-1", false},
	}
	for _, c := range cases {
		a := &Action{Seq: 1, Actor: c.actor, Ctx: c.ctx, Op: OpUpdate, Entity: "issue:1", Changes: map[string]any{"title": "x"}}
		expects, _ := m.Evaluate(a)
		if c.allowed && len(expects) != 0 {
			t.Errorf("%s in %s: want allowed, got %+v", c.actor, c.ctx, expects)
		}
		if !c.allowed && (len(expects) != 1 || expects[0].Law != Law1) {
			t.Errorf("%s in %s: want Law 1 rejection, got %+v", c.actor, c.ctx, expects)
		}
	}
}

const revokeTrace = testSchema + `
{"t":"grant","seq":1,"actor":"user:jad","capabilities":["issue.read","issue.create","issue.edit"]}
{"t":"action","seq":2,"actor":"user:jad","ctx":"op-1","op":"create","entity":"issue:1","attrs":{"title":"x"},"result":"accepted"}
{"t":"event","action_seq":2,"actor":"user:jad","entity":"issue:1","action":"create","at":"2026-10-25T14:00:00Z"}
{"t":"action","seq":3,"actor":"user:jad","ctx":"op-2","op":"read","entity":"issue:1","result":"accepted"}
{"t":"action","seq":4,"actor":"user:jad","ctx":"op-2","op":"update","entity":"issue:1","changes":{"points":1},"result":"accepted"}
{"t":"event","action_seq":4,"actor":"user:jad","entity":"issue:1","action":"update","at":"2026-10-25T14:00:01Z"}
{"t":"revoke","seq":5,"actor":"user:jad","capabilities":["issue.edit"]}
{"t":"action","seq":6,"actor":"user:jad","ctx":"op-2","op":"update","entity":"issue:1","changes":{"points":2},"result":"accepted"}
{"t":"event","action_seq":6,"actor":"user:jad","entity":"issue:1","action":"update","at":"2026-10-25T14:00:02Z"}
`

func TestRevocationTakesEffectOnNextAction(t *testing.T) {
	res := Check("revoke", strings.NewReader(revokeTrace))
	if res.Err != nil {
		t.Fatal(res.Err)
	}
	if len(res.Findings) != 1 {
		t.Fatalf("want one finding, got %+v", res.Findings)
	}
	f := res.Findings[0]
	if f.Seq != 6 || f.Law != Law5 || f.Check != "issue.edit" {
		t.Errorf("want Law 5 at seq 6 for issue.edit, got %+v", f)
	}
}

const divergenceTrace = testSchema + `
{"t":"grant","seq":1,"actor":"user:jad","capabilities":["issue.read","issue.create"]}
{"t":"action","seq":2,"actor":"user:jad","ctx":"op-1","op":"create","entity":"issue:1","attrs":{"title":"x"},"result":"accepted"}
{"t":"event","action_seq":2,"actor":"user:jad","entity":"issue:1","action":"create","at":"2026-10-25T14:00:00Z"}
{"t":"action","seq":3,"actor":"user:jad","ctx":"op-2","op":"read","entity":"issue:1","result":"accepted"}
{"t":"action","seq":4,"actor":"user:jad","ctx":"op-2","op":"update","entity":"issue:1","changes":{"points":1},"result":"rejected","rejection":{"rejection_type":"schema","check":"field.type_mismatch","required":"integer","actor_had":"1"}}
{"t":"event","action_seq":4,"actor":"user:jad","entity":"issue:1","action":"update","at":"2026-10-25T14:00:01Z"}
`

func TestStateDivergenceAndSpuriousEvent(t *testing.T) {
	res := Check("divergence", strings.NewReader(divergenceTrace))
	if res.Err != nil {
		t.Fatal(res.Err)
	}
	var checks []string
	for _, f := range res.Findings {
		checks = append(checks, f.Law+"/"+f.Check)
	}
	want := LawR + "/rejection.check " + Law4 + "/law4.event_spurious"
	if got := strings.Join(checks, " "); got != want {
		t.Errorf("findings %q, want %q", got, want)
	}
}

func TestUnknownFieldsIgnored(t *testing.T) {
	trace := testSchema + `
{"t":"grant","seq":1,"actor":"user:jad","capabilities":["issue.create"],"issued_by":"idp"}
{"t":"action","seq":2,"actor":"user:jad","ctx":"op-1","op":"create","entity":"issue:1","attrs":{"title":"x"},"result":"accepted","latency_ms":3}
{"t":"event","action_seq":2,"actor":"user:jad","entity":"issue:1","action":"create","at":"2026-10-25T14:00:00Z","bus":"kafka"}
`
	res := Check("unknown-fields", strings.NewReader(trace))
	if res.Err != nil || len(res.Findings) != 0 {
		t.Errorf("unknown fields must be ignored: err %v, findings %+v", res.Err, res.Findings)
	}
}

func TestSchemaEvolutionReplaces(t *testing.T) {
	trace := testSchema + `
{"t":"schema","entity_type":"issue","fields":{"title":{"type":"string"},"severity":{"type":"integer"}},"requires":{"create":"issue.create"}}
{"t":"grant","seq":1,"actor":"user:jad","capabilities":["issue.create"]}
{"t":"action","seq":2,"actor":"user:jad","ctx":"op-1","op":"create","entity":"issue:1","attrs":{"severity":2},"result":"accepted"}
{"t":"event","action_seq":2,"actor":"user:jad","entity":"issue:1","action":"create","at":"2026-10-25T14:00:00Z"}
`
	res := Check("evolution", strings.NewReader(trace))
	if res.Err != nil || len(res.Findings) != 0 {
		t.Errorf("second schema must replace the first: err %v, findings %+v", res.Err, res.Findings)
	}
}
