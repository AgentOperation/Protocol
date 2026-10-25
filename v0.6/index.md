---
title: Agent Operation Protocol v0.6
---

# Agent Operation Protocol (AOP)

| | |
|---|---|
| Version | 0.6 |
| Status | Draft (see §9 for the stability of each section) |
| Date | 2026-10-25 |
| This version | https://agentoperationprotocol.org/v0.6/ |
| Previous version | https://agentoperationprotocol.org/v0.5/spec |
| Conformance trace format | [trace-format](./trace-format) (normative) |
| Checker | `aop check`, in the [specification repository](https://github.com/AgentOperation/Protocol) |
| License | CC BY 4.0 for this text; MIT for the checker and traces |
| Feedback | [RFC process](https://github.com/AgentOperation/Protocol/blob/main/RFC-PROCESS.md), issues labelled `rfc` |

AOP is six laws a system must enforce at its API boundary so that any actor,
human or agent, can act on a shared operational graph without breaking it.

The key words MUST, MUST NOT, SHOULD, SHOULD NOT and MAY are to be interpreted
as described in RFC 2119 when they appear in capitals. Sections are numbered so
that a comment can cite "§4.1" and a conformance report can cite the clause it
checked.

## 1. Introduction

### 1.1 What AOP is

A shared operational graph is a set of entities and relations that several
actors read and change through one boundary: a task board that agents and
people both update, a CRM that automations write into, a knowledge base that
several assistants edit. AOP is the behavioural contract that boundary enforces.
It says nothing about how the graph is stored, carried or displayed (§2.2).

### 1.2 Why a bundle

None of the six laws is new. Read-before-write is optimistic concurrency.
Schema validation, referential integrity, event emission, least privilege and
state machines are each decades old. AOP does not claim to have invented any of
them. It claims three things:

1. **They are one contract, not six options.** Each law closes a failure that
   the others leave open (table below). A system that enforces five of them is
   not "mostly safe"; it has one open door, and an actor that acts a thousand
   times an hour will find it.
2. **Agents change the cost of the gaps.** The failures below were tolerable
   when actors were people who acted slowly, noticed oddities and asked. An
   agent acts from a stale read in milliseconds, retries on error, and never
   asks. The same gaps now produce lost work at machine speed, with no one
   watching.
3. **A fixed list can be checked.** "Good API design" cannot be tested.
   Six named laws with a rejection format and a trace format can
   (§7). The bundle exists so that an implementer, a reviewer and a tool can
   agree on what was checked.

| Missing law | What goes wrong with agents acting on the graph |
|-------------|------------------------------------------------|
| 1 Read before write | two agents overwrite each other from stale copies; the lost update is silent |
| 2 Validate schema | one malformed write propagates to every subscriber; the error surfaces far from its cause |
| 3 Graph integrity | dangling relations and cycles make traversal, planning and audit unreliable |
| 4 Emit events | nobody can answer "which actor did this, when"; no replay, no subscription, no audit |
| 5 Capabilities at action time | a revoked agent keeps acting on a cached grant until its session ends |
| 6 Lifecycle gates | an agent skips review by writing the final state directly |

### 1.3 Who the subject is

AOP constrains the **governed system**: the component that owns the graph and
answers requests at its API boundary. Conformance (§7) is a property of a
system. Actors are the parties whose requests the system accepts or rejects;
AOP does not certify actors. An actor MAY be called well-behaved when it never
submits a request the laws require the system to reject, but that is a
property of the actor's design, not an AOP claim.

Every law below is therefore written as an obligation on the system
("the system MUST reject…"). Where v0.5 wrote "an actor must", read it as the
system refusing the actor; §10 lists the change.

### 1.4 Conventions

- "System" means the governed system. "Actor" means any identity that submits
  requests: a person, an AI agent, an adapter, an automation. When a gateway
  admits an agent acting on behalf of a principal (for example under PACT),
  the actor is the principal the system's own authorization ran with, not the
  executor identity that carried the request.
- "Mutation" means create, update, delete, relate, unrelate and transition.
  "Read" is the only query AOP speaks about. A request that mutates several
  entities is several mutations, each with its own event.
- Each law has three parts: the statement, the rationale, and the conformance
  clause (what a checker observes). Only the statement and the conformance
  clause are normative.

## 2. Scope

### 2.1 In scope

Actions submitted to a system that stores entities and relations, emits
events and holds grants of authority for actors. AOP governs what the system
accepts, rejects, emits and records at that boundary.

### 2.2 Non-goals

AOP does not define, and a conformance claim says nothing about:

- transport (HTTP, gRPC, queues, in-process calls are all equal);
- serialization (any encoding that can carry the rejection fields of §5);
- actor discovery, registry or enumeration;
- authentication: the actor's identity is established before any AOP-governed
  action, AOP decides what an authenticated actor may do;
- storage, indexing or replication of the graph;
- event delivery guarantees (at-most-once, at-least-once, exactly-once);
- conflict resolution strategy (merge policies, locking algorithms, CRDTs):
  AOP requires conflicts to surface as typed rejections, nothing more;
- orchestration between actors, consensus, workflow engines.

## 3. Terms

| Term | Meaning |
|------|---------|
| Actor | Any identity that submits actions to the system |
| Operational graph | The governed set of entities, relations and their lifecycle states |
| Entity | A typed node in the graph with declared fields, optionally with a lifecycle state |
| Relation | A typed, directed edge between two entities |
| Schema | The declared fields, relations, lifecycle and required capabilities of an entity type |
| Capability | A named grant of authority permitting a class of action; checked at action time; revocable |
| Lifecycle gate | A declared transition between two states, with the capability it requires |
| Operation context | The unit within which a read counts for Law 1: a request, a transaction, a session step, as the system defines it and declares |
| Mutation | Create, update, delete, relate, unrelate, transition |
| Rejection | A structured, typed refusal (§5); never silent |
| Event | The record the system emits for every accepted mutation (§6) |
| Audit log | Where governance rejections are recorded (§5.3) |
| Conformance | The property of a system that satisfies §4, §5 and §6 in full, shown by a trace (§7) |
| Binding | A documented mapping of a system's primitives to AOP's terms, with its coverage per law (§7.4) |

## 4. The six laws

### 4.1 Law 1 — Read before write

**Statement.** The system MUST reject a mutation of an existing entity unless
the requesting actor has read that entity within the current operation
context.

**Rationale.** An actor that mutates what it has not read is acting on an
assumption. Requiring the read puts the decision on current state and makes
the lost-update class of errors visible as a rejection instead of a silent
overwrite.

**Conformance.** The system tracks, per actor and operation context, which
entities were read. A mutation on an entity absent from that set is rejected
before application with `rejection_type: aop_law`, `check:
law1.read_before_write`. Creation of a new entity is exempt. For `relate` and
`unrelate` the read applies to the source entity; the target's existence is
Law 3. The system MUST declare what its operation context is (§3) so that a
trace can be judged.

### 4.2 Law 2 — Validate schema before mutation

**Statement.** The system MUST reject a mutation that does not conform to the
entity type's declared schema: unknown fields, type mismatches, values outside
a declared enumeration, missing required fields on create, undeclared relation
names, relation targets of the wrong type.

**Rationale.** Validation at the boundary keeps malformed data out of the graph
and out of every subscriber downstream.

**Conformance.** Validation happens before the mutation is applied; the entity
is unchanged on rejection. The rejection has `rejection_type: schema` and
`check` names the failing field or relation; `required` states the expected
type or values; `actor_had` carries the offending value.

### 4.3 Law 3 — Preserve graph integrity

**Statement.** The system MUST reject a mutation that would leave a dangling
relation, create a relation to a missing entity, or close a cycle on a
relation the schema declares acyclic. Deletions MUST apply the schema's
declared rule for each relation (detach, restrict, cascade) atomically.

**Rationale.** A graph with broken references or forbidden cycles cannot be
traversed, planned over or audited with confidence.

**Conformance.** Relation targets are checked for existence (`rejection_type:
not_found`, `check: graph.relation_target_exists`) and for cycles where
declared (`rejection_type: aop_law`, `check: law3.acyclic`). A delete that a
`restrict` relation forbids is rejected (`rejection_type: conflict` or
`aop_law`, `check: graph.on_delete_restrict`). A mutation of a missing entity
is `not_found`; a create of an existing id is `conflict`. An accepted delete removes or cascades as declared,
in the same atomic step.

### 4.4 Law 4 — Emit an event for every mutation

**Statement.** The system MUST emit a structured event for every accepted
mutation before it returns success to the caller. Actors cannot opt out.

**Rationale.** Events are the basis of audit, replay, subscription and
integration. A mutation without an event did not happen as far as the rest of
the system can tell.

**Conformance.** Each event identifies at least the actor, the entity, the
action type and the time (§6.1). Partial emission (events for some mutations,
not others) is non-conformant. In a trace, the event for an accepted mutation
appears before the next action.

### 4.5 Law 5 — Act within declared capabilities, checked at action time

**Statement.** The system MUST check, at the moment of each action, that the
actor holds the capability the action requires. A capability revoked between
two requests MUST take effect on the next request.

**Rationale.** Authority cached at session start outlives its grant. Least
privilege only means something when the check happens where the action does.

**Conformance.** Every operation and every declared transition names its
required capability (in the schema, §4.2 and §4.6). The rejection has
`rejection_type: capability`, `check` names the missing capability, `actor_had`
lists what the actor held at that moment.

### 4.6 Law 6 — Respect lifecycle gates

**Statement.** The system MUST reject a transition that the entity type's
declared state machine does not contain, and a declared transition whose
required capability the actor does not hold. There are no undeclared paths
between states.

**Rationale.** Lifecycle gates are how a graph encodes its workflow. An actor
that can write the final state directly has bypassed everyone the workflow
meant to involve.

**Conformance.** The system holds a declared state machine per entity type
with a required capability per transition. A reverse move is a transition
declared like any other. An undeclared transition is rejected with
`rejection_type: lifecycle_gate`, `check: transition.declared`; a declared one
without the capability with `rejection_type: lifecycle_gate` and `check` naming
the capability.

## 5. Rejections

### 5.1 Fields

Every rejection MUST carry these four fields, in whatever encoding the
system uses:

| Field | Content |
|-------|---------|
| `rejection_type` | one of §5.2 |
| `check` | the specific check that failed, stable and documentable (for example `law1.read_before_write`, `issue.publish`, `field.type_mismatch`) |
| `required` | what would have satisfied the check, in words an actor can act on |
| `actor_had` | what the actor held or sent that was judged; `null` when nothing applies |

### 5.2 Rejection types

| Type | Governance? | Used for |
|------|-------------|----------|
| `permission` | yes | an identity-level refusal outside capabilities (the system's own permission model) |
| `capability` | yes | Law 5 |
| `lifecycle_gate` | yes | Law 6 |
| `aop_law` | yes | Law 1 and the cycle rule of Law 3 |
| `schema` | no | Law 2 |
| `not_found` | no | missing relation target, missing entity |
| `conflict` | no | a `restrict` delete, a version or state conflict the system detects |
| `rate_limit` | no | throttling; MAY be used, never required by AOP |

### 5.3 Audit

A governance rejection (types marked yes above) MUST be recorded in the
system's audit log with the actor, the entity, the `rejection_type`, the
`check` and the time. Non-governance rejections are returned to the caller and
need no audit record.

### 5.4 Precedence: Law 5 before existence

When an action fails the operation's capability check (§4.5) and also a
non-governance check (a missing entity, a schema error, a conflict), the
system MUST answer the capability rejection (`capability` or `permission`).
`not_found` is returned only to an actor who holds the read capability for
that entity type; otherwise an actor who may not read a type could learn which
ids exist by probing. A checker treats the capability reason as the only
acceptable one when it applies (trace-format §4).

### 5.5 Silent rejection is non-conformant

A system that drops a request without a structured rejection, or that returns
success without applying the mutation, is non-conformant whatever else it
does. An over-strict system (one that rejects more than the laws require) is
conformant provided its rejections carry §5.1 (see §8).

## 6. Events

### 6.1 Fields

An event MUST identify the actor, the entity, the action type (create, update,
delete, relate, unrelate, transition) and the time of the mutation. It MAY
carry more (the changed fields, a correlation id, a schema version). CloudEvents
is a suitable envelope and is not required.

### 6.2 Before success

The event is emitted, or durably queued for emission, before the system
answers the caller with success. A transactional outbox satisfies this; a
best-effort publish after the response does not.

### 6.3 Not specified

Delivery semantics, retention, topic layout and subscriber behaviour are
outside AOP (§2.2).

## 7. Conformance

### 7.1 Who may claim it

A **system** may claim AOP conformance when it enforces all six laws (§4),
the rejection rules (§5) and the event rules (§6). There are no partial
conformance tiers. A system that enforces some laws documents that as
coverage in a binding (§7.4); it does not claim conformance.

### 7.2 Evidence

The evidence for a claim is a conformance trace: a record of what the system
was told, what actors asked, how it answered and what it emitted, in the
format of [trace-format](./trace-format). A trace produced by the system's own
logs or test harness is evidence. A trace written by hand from documentation
is a statement of intent and MUST say so in its first record.

### 7.3 The checker

`aop check <trace>` replays a trace against the laws and reports every action
whose recorded answer differs from what §4 to §6 require. Exit code 0 means
the trace shows no violation. The checker is the reference reading of this
text: where the checker and this document disagree, file an issue; the
document is corrected or the checker is, and the change is logged.

A conformance claim SHOULD link the trace and the checker version used.
Running `aop check` in continuous integration on traces produced by the
system's test suite is the intended way to keep a claim true.

### 7.4 Bindings and coverage

A binding maps a system's own primitives to AOP's terms (actor, entity,
capability, lifecycle, operation context) and records, per law, whether the
system enforces it (`enforced`), enforces part of it (`partial`) or does not
(`absent`), each with evidence. Bindings live in the specification repository
under `bindings/<system>/` with a README, a manifest and a trace, and are
listed on the implementations page. A binding is not a conformance claim; it
is the honest state of one system and the shortest path to conformance.

### 7.5 Badge

A system displays the AOP conformance badge only with a link to a passing
trace and the checker version. A badge without that link is a self-assertion
and readers should treat it as one.

## 8. Extensions

A system MAY enforce additional laws (domain constraints, stricter contexts,
further required fields) provided none of the six laws is weakened and every
additional rejection carries §5.1. A checker reports such rejections as
over-rejections, for information, not as violations.

## 9. Stability

| Section | Stability | Meaning |
|---------|-----------|---------|
| §1 Introduction | informative | may be rewritten without a version change |
| §2 Scope | provisional | may change in a minor version with a changelog entry |
| §3 Terms | provisional | names may change; meanings only with a minor version |
| §4 The six laws, statements | stable | changes only in a new major version |
| §4 conformance clauses | provisional | the checks may be sharpened in a minor version |
| §5 Rejections | provisional | the four fields are stable; the type list may grow |
| §6 Events | provisional | |
| §7 Conformance | experimental | the trace format and checker are new in 0.6 and may change in any version |
| §8 Extensions | provisional | |
| Annex B | informative | |
| trace-format | experimental | versioned with this document |

Stability labels are a promise about the text, not about any implementation.

## 10. Changes from v0.5

- One version: v0.5 referred to itself as both 0.5 and 1.0 and named a
  reference implementation that did not exist. v0.6 names none; evidence is a
  trace (§7.2).
- One subject: the system is the subject of every law (§1.3). v0.5 addressed
  actors in the statements and the system in the conformance clauses.
- §1.2 states why the six laws are one contract.
- Numbered sections, RFC 2119 keywords, a stability table (§9).
- §7 replaces "Claiming Compliance" and "Compliance Levels": conformance by
  trace, the checker, bindings with coverage, the badge rule.
- Law 3 names the deletion rules (detach, restrict, cascade) and the acyclic
  declaration. Law 6 drops the "reversible" flag: a reverse move is a declared
  transition.
- Rejection types gain a governance column; `rate_limit` is listed as optional.
- The glossary adds operation context, binding and audit log.
- §5.4 adds the precedence of the capability check over existence and other
  non-governance checks, closing an existence leak the v0.5 text allowed.

## Annex A. Examples (informative)

One conformant and one non-conformant case per law, with the expected
rejection. The pseudocode is implementation-agnostic; the JSON is the
rejection of §5.1.

**Law 1**

```
read("issue:42")                         // ctx op-1
update("issue:42", {status: "in-progress"})   // accepted
```
```
update("issue:42", {status: "in-progress"})   // no read in op-2 → rejected
```
```json
{"rejection_type":"aop_law","check":"law1.read_before_write",
 "required":"issue:42 must be read within operation context op-2 before mutation","actor_had":null}
```

**Law 2**

```json
{"rejection_type":"schema","check":"field.type_mismatch",
 "required":"priority must be one of: low, medium, high, critical","actor_had":"integer 9001"}
```

**Law 3**

```json
{"rejection_type":"not_found","check":"graph.relation_target_exists",
 "required":"relation target issue:999 must exist","actor_had":null}
```
```json
{"rejection_type":"aop_law","check":"law3.acyclic",
 "required":"relation blocks is acyclic; issue:99 -> issue:42 would close a cycle","actor_had":null}
```

**Law 4** has no rejection: the non-conformant case is a system that answers
success without an event. A checker reports it as a violation on the accepted
mutation.

**Law 5**

```json
{"rejection_type":"capability","check":"issue.publish",
 "required":"actor must hold capability issue.publish","actor_had":["issue.read","issue.comment"]}
```

**Law 6**

```json
{"rejection_type":"lifecycle_gate","check":"transition.declared",
 "required":"no declared transition from published to draft","actor_had":null}
```
```json
{"rejection_type":"lifecycle_gate","check":"issue.publish",
 "required":"transition review -> published requires capability issue.publish","actor_had":["issue.read","issue.edit"]}
```

## Annex B. Error envelope mapping (informative)

AOP says nothing about transport (§2.2). Where a system answers over HTTP, the
four rejection fields fit RFC 9457 problem details as extension members, and
they line up with the 12-Factor AI-enabled CLI's corrective error model
(Factor 4) when the system is reached through a CLI:

| AOP §5.1 | RFC 9457 member | 12fc Factor 4 |
|----------|-----------------|---------------|
| `rejection_type` | `type` (a URI naming the AOP type) and `status` | exit code class (Factor 11: 3 not found, 4 conflict, 5 permission or capability, 6 transient) |
| `check` | extension member `check` | the stable error code |
| `required` | extension member `required`, `detail` for prose | the suggestion |
| `actor_had` | extension member `actor_had` | the echoed input |

A PACT-admitted request that AOP then rejects receives the system's own
denial (PACT §13.4 leaves its shape to the deployment); the mapping above is
one such shape.

## Annex C. Trace format (normative)

The record types, replay rules, verdict classes and exit codes are specified
in [trace-format](./trace-format), versioned with this document.
