# AOP binding: ctxt

Read against `next@795af1ba` of the ctxt repo (2026-10-25). `main@73fed84a`
lags `next` by 878 commits and has none of the auth, scope or sharing code
cited here; `feat/over-api@35b6de43` is fully contained in `next`. Paths
below are relative to the ctxt repo root; line ranges are from `next`.

| Law | Verdict | Evidence file |
|-----|---------|---------------|
| 1 Read before write | absent | `internal/service/objects_write.go` |
| 2 Validate schema | partial | `internal/server/http/handlers_objects.go`, `handlers_inbox.go` |
| 3 Graph integrity | partial | `internal/service/links.go`, `internal/service/service.go` |
| 4 Emit events | partial | `internal/events/topics.go`, `internal/service/service.go`, `links.go` |
| 5 Capabilities at action time | enforced | `internal/server/http/scope.go`, `middleware_auth.go` |
| 6 Lifecycle gates | partial | `internal/storage/storage.go`, `internal/service/service_inbox.go` |
| Rejection semantics | partial | `internal/server/http/errors.go`, `internal/security/events.go` |

## What ctxt is

ctxt (ContextHelp) is a local-first knowledge capture and context engine in
Go: a `dpkms` daemon stores "knowledge objects" (captures, notes, mail,
clipboard, meetings) in SQLite or Postgres, runs them through enrichment
pipelines, links them to canonical entities through `@mentions`, and serves
them to humans and agents over REST, gRPC and MCP. A `ctxt` CLI and web UI
are pure API clients. Objects can be federated to other instances and
shared with other principals under per-viewer visibility policies.

## AOP vocabulary in ctxt

- **Operational graph**: the `objects` table plus the `edges` table (typed
  object-to-object links, object-to-entity mention edges) and the `entities`
  table, behind `storage.ObjectStore` / `EdgeStore` (`internal/storage/storage.go`).
- **Actor**: `auth.Principal` (`internal/auth/auth.go:40-66`): kind owner,
  person, device or peer; carries `Roles` and the effective `Scopes` set.
  A private instance (no auth chain) treats every caller as the owner with
  every scope (`internal/auth/scope.go:293-307`).
- **Entity**: `storage.KnowledgeObject` (`internal/storage/types.go:11-60`),
  plus `storage.Edge` and `storage.Entity`. The trace uses `object:<id>`.
- **Capability**: `auth.Scope`, grammar `verb:resource`
  (`internal/auth/scope.go:11-16`): `read:objects`, `write:objects`,
  `delete:objects`, `write:inbox`, `process:inbox`, `delete:edges`, ...
  Roles expand to scope bundles at authentication time
  (`scope.go:201-222`). Adapters have a second, unrelated capability
  notion (`internal/adapter/adapter.go:24-57`) that gates adapter methods,
  not actors.
- **Lifecycle**: `KnowledgeObject.Status`, a free string
  (`types.go:31`) with the values `inbox`, `active`, `discarded`, `raw`
  in use (`types.go:249`). Moves happen through
  `ObjectStore.TransitionStatus` (`storage.go:206-211`).

## Law 1: Read before write

Statement: an actor must read the current state of an entity before mutating
it; blind writes are rejected.

ctxt today: `PatchObject` reads the stored row itself and overwrites it
(`internal/service/objects_write.go:65-69`, `98-101`). Nothing tracks whether
the caller read the object; there is no `If-Match`, version or read token
on `PATCH /objects/{id}` (`internal/server/http/handlers_objects.go:55-79`).
`TransitionStatus` is a conditional write on the expected status
(`internal/storage/sqlite/objects.go:436-451`), which prevents two racing
triages but does not require the actor to have read.

> `obj, err := s.Store(ctx).Objects().Get(ctx, id)` (objects_write.go:66)

Verdict: **absent**. Gap: accept an `If-Match: <change_seq>` (the
`ChangeSeq` the store already stamps, `types.go:47-52`) on PATCH and the
transition routes and answer 409 when it is missing or stale.

## Law 2: Validate schema before mutation

Statement: mutations conform to the entity's declared schema; mismatches
are rejected before application with a structured error naming the field.

ctxt today: `PATCH /objects/{id}` decodes into the typed `ObjectPatch`
with unknown fields and trailing data refused
(`handlers_objects.go:39-53`); a type mismatch is a 400 from the JSON
decoder. Mentions are validated against the `@ns.slug` grammar
(`objects_write.go:53-63`). But `POST /inbox` decodes leniently, ignoring
unknown fields (`internal/server/http/handlers_inbox.go:30-33`), and there
is no per-type schema registry: `type` and `subtype` are free strings.
Rejections carry a code and message, not the failing field and expected type.

> `dec.DisallowUnknownFields()` (handlers_objects.go:43)

Verdict: **partial**. Gap: use `decodeStrict` on every write route and
return the field name and expected type in `error.details`.

## Law 3: Preserve graph integrity

Statement: no orphaned entities, dangling relations or forbidden cycles;
deletes cascade according to declared rules.

ctxt today: `CreateLink` checks that both objects exist before writing the
edge and its inverse in one transaction (`internal/service/links.go:56-93`);
a missing end is 404 `NOT_FOUND`. `DeleteObject` removes the object, its
edges and its blob (`internal/service/service.go:564-580`). No acyclic rule
is declared for any link type, and a mention of an unknown entity creates a
thin entity row rather than being refused (`service.go:370-373`,
`service.go:436`).

> `if _, err := s.Store(ctx).Objects().Get(ctx, end[1]); err != nil {` (links.go:68)

Verdict: **partial**. Gap: declare per-link-type constraints (acyclic,
on_delete) in `internal/graph` and check them in `CreateLink`.

## Law 4: Emit events for every action

Statement: every mutation emits an event identifying actor, entity, action
and timestamp before the success response; partial emission is non-conformant.

ctxt today: the topics follow kit's 4-segment past-tense notation
`ctxt.<category>.<object>.<action>` (`internal/events/topics.go:5-27`,
ADR-066 §Decision, `docs/decisions/ADR-066-ambient-capture-substrate.md:63`).
Events are published, after the write and before the return, for:
raw store (`service.go:376-378`), inbox capture (`service_inbox.go:58-60`),
triage (`service_inbox.go:127-129`), update (`service.go:560-566`), delete
(`service.go:578-580`) and pipeline ingest (`internal/jobs/worker.go:523-544`).
No event is published for: link create and delete (`links.go`, no
`Bus.Publish`), inbox discard (`service_inbox.go:133-141`), inbox clear
(`service_inbox.go:269-273`, a direct `Update`), aliases, reminders,
pending-entity approval, saved searches, feeds, pipelines. The payloads
carry no actor (`topics.go:138-158`); the CloudEvent `source` is the
emitting subsystem (`"service.objects"`). The in-process `LocalBus`
dispatches asynchronously and swallows handler errors
(`internal/events/bus.go:35-56`); callers discard the publish result
(`_ = s.Bus.Publish(ctx, ev)`).

> `TopicObjectUpdated  bus.Topic = "ctxt.runtime.object.updated"` (topics.go:13)

Verdict: **partial**. Gap: one `emit(ctx, action, obj)` helper that reads
the principal from `ctx` and is called by every service mutation, with
link, discard, clear and alias topics added.

## Law 5: Act within declared capabilities

Statement: capability checks happen at action time, not session start; a
revoked capability takes effect on the next request; rejections name the
missing capability.

ctxt today: every `/api/v1` route declares exactly one scope
(`internal/server/http/routes.go:62-74`, `174-179`) and is mounted behind
`RequireScope` (`server.go:216-229`); every gRPC method likewise
(`internal/server/grpc/scope.go:58-77`). `RequireAuth` runs the
authentication chain on every request (`middleware_auth.go:41-45`), so the
`Scopes` set is rebuilt per request from the principal registry; a revoked
key "stops working at once" (`internal/auth/apikey.go:89-92`). A missing
scope is 403 `INSUFFICIENT_SCOPE` with `details.required_scope`
(`scope.go:49-62`). A second gate, `RequireCapability`, closes routes to
restricted shared viewers (`capabilities.go:266-285`, ADR-080 §4).

> `if !p.HasScope(scope) {` (scope.go:34)

Verdict: **enforced** at the API boundary. Caveats: a private instance
(loopback, no auth chain) grants every scope to every caller
(`scope.go:293-307`), and the kit policy veto on `pre_persisted` surfaces
as a 409 conflict, not a permission rejection
(`internal/policy/publisher.go:30-33`).

## Law 6: Respect lifecycle gates

Statement: a declared state machine per entity type; each transition
declares a required capability; undeclared transitions are always rejected.

ctxt today: three transitions exist, hard-coded: `inbox -> active`
(triage, `service_inbox.go:96`), `inbox -> discarded` (discard,
`service_inbox.go:137`), `active -> inbox` (enqueue compensation,
`service_inbox.go:123`). All sit behind `process:inbox`
(`routes.go:177-179`). `TransitionStatus` refuses a move unless the object
is in the expected status (`storage.go:206-211`), but a wrong-state move is
reported as `ErrNotFound` (404), not as a lifecycle rejection. There is no
declared machine: `Status` is a free string, `ClearInbox` sets it through a
plain `Update` (`service_inbox.go:269-271`), and no transition declares its
own capability beyond the route scope.

> `// or one in any other status, wraps ErrNotFound.` (storage.go:210)

Verdict: **partial**. Gap: declare the status machine in `storage`
(states, transitions, required scope each) and have `TransitionStatus`
consult it and return a typed transition error.

## Rejection semantics

ctxt returns one envelope for every refusal
(`internal/server/http/errors.go:25-35`):

```json
{"error":{"code":"INSUFFICIENT_SCOPE","message":"missing scope process:inbox","details":{"required_scope":"process:inbox"}}}
```

| AOP field | ctxt today |
|-----------|------------|
| `rejection_type` | implied by the HTTP status and `code` (`INSUFFICIENT_SCOPE`, `NOT_SHARED`, `NOT_FOUND`, `INVALID_REQUEST`, `CONFLICT`); never named as a class |
| `check` | `code`; for a scope denial `details.required_scope` names the scope |
| `required` | `message`, free text |
| `actor_had` | never returned |

Refusals are never silent, but governance refusals are not logged
individually: `RequireScope` only calls `sec.RecordACLDenial`
(`scope.go:35-37`), which writes an audit row only once a principal passes
10 denials in 60 s (`internal/security/events.go:328-341`, `85-88`). The
append-only `AuditStore` (`internal/storage/storage.go:162-171`) is written
by the dedup step and the security emitter only
(`internal/pipeline/steps/dedup_step.go:134`, `security/events.go:511`).
A policy veto maps to 409 `CONFLICT` (`policy/publisher.go:30-33`).

Verdict: **partial**. Gap: emit the four fields from `WriteError` and
append one `AuditEntry` per 403.

## Closing

ctxt may not claim AOP conformance today: Law 1 is absent, Laws 2, 3, 4,
6 and the rejection semantics are partial. The shortest path is Law 4 and
rejections first (a single mutation-event helper that carries the
principal, and an audit row per 403 with the four fields), then a declared
status machine for Law 6; Law 1 needs an `If-Match` on the write routes
and is the only law that changes the API contract.
