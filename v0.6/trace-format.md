# AOP v0.6 — Conformance Trace Format

Status: Draft, part of AOP v0.6. Normative for `aop check` and for any
conformance claim that cites a trace. RFC 2119 keywords apply.

A conformance trace is the evidence that a governed system enforces the six
laws. It records, in order, what the system was told (schema, grants), what
actors asked (actions), how the system answered (accepted or a structured
rejection), and what it emitted (events, audit entries). `aop check` replays
the trace with its own model of the graph and reports every place where the
system's answer differs from what the laws require.

A trace says nothing about transport, storage or wire format: a system
produces it from its own logs, test harness or request journal.

## 1. File

- JSON Lines (RFC 7464 is not required; one JSON object per line, UTF-8,
  `\n` separated). Empty lines are ignored. A line that is not a JSON
  object is a parse error.
- Every record carries `"t"`: the record type, one of `schema`, `grant`,
  `revoke`, `action`, `event`, `audit`, `note`.
- Order is the order of occurrence in the system. Replay is sequential.
- Unknown record types MUST be rejected by a checker. Unknown fields inside a
  known record MUST be ignored (forward compatibility).

## 2. Identifiers

| Kind | Form | Example |
|------|------|---------|
| actor | `<kind>:<id>`, free text after the first colon | `agent:planner`, `user:jad` |
| entity | `<type>:<id>`; `<type>` is a declared entity type | `issue:42` |
| operation context | opaque string; the unit inside which a read counts for Law 1 | `op-7`, a request id |
| capability | a name without whitespace, as the system itself spells it: dotted (`issue.publish`), colon-separated (`events:write`) or slash-separated | `issue.publish`, `write:objects` |
| sequence | `seq`, positive integer, unique per trace, strictly increasing in file order | `12` |
| tenant or scope | not modelled in 0.6; a multi-tenant system writes the tenant into the entity id or declares one entity type per tenant, and says so in a `note` (open question, section 7) | `lead:acme/lead_1` |

## 3. Records

### 3.1 `schema`

Declares one entity type. MUST appear before any action on that type. A second
`schema` for the same type replaces the first (schema evolution in a trace).

```json
{"t":"schema","entity_type":"issue",
 "fields":{
   "title":    {"type":"string","required":true},
   "priority": {"type":"enum","values":["low","medium","high","critical"]},
   "points":   {"type":"integer"}},
 "relations":{
   "blocks":   {"target":"issue","acyclic":true,"on_delete":"detach"},
   "owner":    {"target":"user","on_delete":"restrict"}},
 "lifecycle":{
   "initial":"draft",
   "transitions":[
     {"from":"draft","to":"review","requires":"issue.submit"},
     {"from":"review","to":"published","requires":"issue.publish"},
     {"from":"review","to":"draft","requires":"issue.edit"}]},
 "requires":{"read":"issue.read","create":"issue.create","update":"issue.edit",
             "delete":"issue.delete","relate":"issue.edit","unrelate":"issue.edit"}}
```

| Field | Rule |
|-------|------|
| `fields.<name>.type` | `string`, `integer`, `number`, `boolean`, `enum`, `entity` (a reference, value is an entity id), `list` |
| `fields.<name>.required` | MUST be present on `create`; default false |
| `fields.<name>.values` | for `enum`: the allowed values |
| `relations.<name>.target` | entity type the relation points to |
| `relations.<name>.acyclic` | when true, Law 3 forbids a relation that closes a cycle over that relation name; default false |
| `relations.<name>.on_delete` | `detach` (relations to or from the deleted entity are removed with it; default), `restrict` (delete MUST be rejected while such relations exist), `cascade` (entities on the other side are deleted too) |
| `lifecycle.initial` | state given on `create` when the create carries no `state` |
| `lifecycle.transitions[]` | the declared state machine; a reverse move is a transition like any other (there is no `reversible` flag: declare the reverse) |
| `lifecycle.transitions[].requires` | capability the actor MUST hold at action time (Law 5 and 6) |
| `requires.<op>` | capability each operation MUST hold; an operation without an entry needs no capability beyond those of the lifecycle |

An entity type without `lifecycle` has no state and rejects every
`transition` as undeclared.

### 3.2 `grant`, `revoke`

```json
{"t":"grant","seq":1,"actor":"agent:planner","capabilities":["issue.read","issue.edit"]}
{"t":"revoke","seq":9,"actor":"agent:planner","capabilities":["issue.edit"]}
```

Capabilities take effect for every later record (Law 5: checked at action
time). An actor with no grant holds nothing.

### 3.3 `action`

One request by one actor and the system's answer.

```json
{"t":"action","seq":2,"actor":"agent:planner","ctx":"op-1",
 "op":"read","entity":"issue:42","result":"accepted"}
{"t":"action","seq":3,"actor":"agent:planner","ctx":"op-1",
 "op":"update","entity":"issue:42","changes":{"priority":"high"},"result":"accepted"}
{"t":"action","seq":4,"actor":"agent:planner","ctx":"op-2",
 "op":"transition","entity":"issue:42","to":"published","result":"rejected",
 "rejection":{"rejection_type":"capability","check":"issue.publish",
              "required":"transition review -> published requires issue.publish",
              "actor_had":["issue.read","issue.edit"]}}
```

The example above is a Law 6 case: a declared transition whose capability the
actor lacks is `lifecycle_gate` (AOP §4.6), as is an undeclared transition.
`capability` (§4.5) is for the operation-level `requires.<op>`. A checker
accepts either type on a transition and labels the finding Law 6.

```json
```

| Field | Rule |
|-------|------|
| `seq`, `actor`, `ctx`, `op`, `result` | required |
| `op` | `read`, `create`, `update`, `delete`, `relate`, `unrelate`, `transition` |
| `entity` | required for every op; on `create` it names the new entity |
| `attrs` | `create`: initial field values; MAY include `state` |
| `changes` | `update`: field values to set; a value of `null` clears a field |
| `relation`, `target` | `relate`, `unrelate` |
| `to` | `transition`: the target state |
| `result` | `accepted` or `rejected` |
| `rejection` | required when `result` is `rejected`: the structured rejection of AOP §5 (`rejection_type`, `check`, `required`, `actor_had`) |
| `at` | optional RFC 3339 timestamp |

Mutations are `create`, `update`, `delete`, `relate`, `unrelate`,
`transition`. `read` is the only query in a trace.

One request that mutates several entities (a signup that creates a lead, a
consent record and a queue entry) is several `action` records, one per entity,
sharing the same `ctx`. Each accepted one needs its own `event` (Law 4): a
system that emits one event for the whole request emits it once per entity in
the trace, or shows the gap.

A mutation on an entity that does not exist is rejected with `not_found`
(`check: entity.exists`); a `create` on an id that exists is rejected with
`conflict` (`check: entity.unique`). Both are reported under Law 3. `create`
does not count as a read of the new entity for Law 1.

### 3.4 `event`

The event the system emitted for an accepted mutation (Law 4).

```json
{"t":"event","action_seq":3,"actor":"agent:planner","entity":"issue:42",
 "action":"update","at":"2026-10-25T14:00:00Z"}
```

| Field | Rule |
|-------|------|
| `action_seq` | the `seq` of the accepted mutation; required |
| `actor`, `entity`, `action`, `at` | required (AOP §4.4: the event identifies actor, entity, action type, timestamp); `actor`, `entity` and `action` MUST equal the action's; `at` is RFC 3339 |

An `event` whose `action_seq` names a rejected action, a `read`, or no action
is a violation (`check: law4.event_spurious`). Two events for one action are a
violation (`law4.event_duplicate`).

Ordering rule: the event for action N MUST appear after action N and before
the next `action` record. That is how a trace shows "emitted before the
success response was returned".

### 3.5 `audit`

The audit log entry for a governance rejection (AOP §5): rejection types
`permission`, `capability`, `lifecycle_gate`, `aop_law`.

```json
{"t":"audit","action_seq":4,"actor":"agent:planner","entity":"issue:42",
 "rejection_type":"capability","check":"issue.publish","at":"2026-10-25T14:00:01Z"}
```

| Field | Rule |
|-------|------|
| `action_seq` | the `seq` of the rejected action; required |
| `actor`, `entity`, `rejection_type`, `check`, `at` | SHOULD be present (AOP §5.3); when present, `actor` and `entity` MUST equal the action's |

MUST appear after the rejected action and before the next `action` record.
Rejections of type `schema`, `not_found`, `conflict`, `rate_limit` need no
audit record.

### 3.6 `note`

Free text for humans; ignored by checkers.

```json
{"t":"note","text":"captured from the tlc test suite, 2026-10-25"}
```

## 4. What a checker replays

The checker keeps its own model: entities (type, fields, state), relations,
capabilities per actor, and the set of entities each `(actor, ctx)` has read.
For every `action` it decides what the laws require and compares with
`result`:

| Law | Required answer |
|-----|-----------------|
| 1 Read before write | a mutation on an existing entity is rejected unless the same actor read that entity in the same `ctx` earlier in the trace (`create` is exempt; `relate` and `unrelate` need a read of `entity`, the source) |
| 2 Validate schema | `create` and `update` are rejected on an unknown field, a type mismatch, an enum value outside `values`, a missing required field on create; `relate` is rejected on an undeclared relation name or a target of the wrong type |
| 3 Graph integrity | `relate` is rejected when the target does not exist (`not_found`, `graph.relation_target_exists`) or would close a cycle on an `acyclic` relation (`aop_law`, `law3.acyclic`); `delete` is rejected while an `on_delete: restrict` relation touches the deleted entity (`conflict` or `aop_law`, `graph.on_delete_restrict`); an accepted `delete` removes (`detach`) or deletes (`cascade`) what the schema says, following relations from the deleted entity to their targets only, recursively; a mutation on a missing entity is `not_found`, a duplicate `create` is `conflict` |
| 4 Emit events | every accepted mutation has exactly one `event` with its `action_seq`, with all four fields, before the next action |
| 5 Capabilities | the actor holds `requires.<op>` at that point of the trace (`capability` or `permission`); evaluated first: when it fails, it is the only acceptable rejection whatever else fails (AOP §5.4), so `not_found` to an actor without the read capability is a §5 violation |
| 6 Lifecycle gates | `transition` is rejected when no declared transition leads from the current state to `to` (`lifecycle_gate`, `transition.declared`), or when the actor lacks the transition's `requires` (`lifecycle_gate` or `capability`, labelled Law 6) |
| §5 Rejection semantics | every rejected action carries the four fields with a known `rejection_type`; governance rejections have an `audit` record before the next action |

Verdicts per action:

- **violation**: the system accepted what a law requires it to reject, or
  emitted no event for an accepted mutation, or rejected without the
  structured fields or without the required audit entry.
- **over-rejection** (information, not a violation): the system rejected an
  action the laws would allow. AOP permits stricter systems (§8), so this is
  reported for the implementer and does not fail the check.
- **state divergence**: a rejected action that the laws would reject for a
  different law or `rejection_type` than the one recorded. Reported as a
  violation of §5 (`check` must name the check that failed).

When several laws reject the same action, a recorded rejection whose
`rejection_type` matches any of them is correct, except that a failed
operation-level capability check takes precedence (AOP §5.4): then only
`capability` or `permission` is correct; an accepted action yields one
violation per law. The checker's model follows the system's recorded answers,
accepted mutations included, so later verdicts are judged against the state
the system actually has. `check` is free text and is never compared.

The check passes when the trace has no violation. Exit codes: `0` pass, `1`
violations, `2` the trace could not be read (parse error, unknown record
type, unknown field type or `on_delete` value in a schema, action on an
undeclared entity type, unknown `op` or `result`, missing required action
fields, duplicate or non-increasing `seq`).

## 5. Minimal conformant trace

```json
{"t":"schema","entity_type":"issue","fields":{"title":{"type":"string","required":true}},"lifecycle":{"initial":"draft","transitions":[{"from":"draft","to":"done","requires":"issue.close"}]},"requires":{"read":"issue.read","create":"issue.create","update":"issue.edit"}}
{"t":"grant","seq":1,"actor":"user:jad","capabilities":["issue.read","issue.create","issue.edit","issue.close"]}
{"t":"action","seq":2,"actor":"user:jad","ctx":"op-1","op":"create","entity":"issue:1","attrs":{"title":"ship v0.6"},"result":"accepted"}
{"t":"event","action_seq":2,"actor":"user:jad","entity":"issue:1","action":"create","at":"2026-10-25T14:00:00Z"}
{"t":"action","seq":3,"actor":"user:jad","ctx":"op-2","op":"read","entity":"issue:1","result":"accepted"}
{"t":"action","seq":4,"actor":"user:jad","ctx":"op-2","op":"transition","entity":"issue:1","to":"done","result":"accepted"}
{"t":"event","action_seq":4,"actor":"user:jad","entity":"issue:1","action":"transition","at":"2026-10-25T14:00:05Z"}
```

## 6. Producing a trace from a real system

- Log at the API boundary, one `action` per request, with the system's
  actual answer. Do not filter rejections out.
- Emit `schema` from the system's own type registry at the start of the
  capture; emit `grant` and `revoke` whenever a capability changes.
- Write `event` records from the event bus or outbox the system already has,
  not from a side channel added for the test.
- A trace written by hand from documented behaviour is allowed for a
  binding, and MUST say so in a `note` record on its first line. It documents
  intent; only a captured trace is evidence of conformance.

## 7. Open questions (from the first three bindings)

Recorded here so that an RFC can pick them up; none changes a law.

- **Tenant or scope.** Multi-tenant systems (AAARRR) refuse cross-tenant reads
  as their central governance check; the format has no tenant notion, so the
  checker reports such a refusal as an over-rejection and only its missing
  audit record as a violation. Candidate: a `tenant` field on entities and
  actors, or capabilities qualified per tenant.
- **Actor-less modes.** A single-user system with authentication off (ctxt's
  private instance) has no actor and grants everything. The spec's non-goals
  leave authentication outside AOP; whether such a mode can appear in a trace
  at all, or is declared out of scope, is open.
- **Transitions gated by a route-level scope** rather than per transition
  (ctxt): the schema can declare the same `requires` on every transition,
  which is truthful but hides that the system has no per-transition gate.
- **States without gates** (AAARRR pages: a free `status` field any editor
  flips): the only honest schema is `transitions: []`, which makes every
  accepted move a Law 6 violation. That is the intended reading.
