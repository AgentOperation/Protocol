# Binding: tlc

Coverage of the AOP v0.6 laws by tlc, the task, track and flow CLI
(`hop.top/tlc`). Evidence is read from the tlc source at commit `0c3f479`
(2026-09-17) and from its operator guide; the trace is hand-written. Paths
below are relative to the tlc repository root.

| Law | Verdict | Evidence |
|-----|---------|----------|
| 1 Read before write | partial | `internal/storage/task_codec.go`, `internal/storage/task_claim.go` |
| 2 Validate schema | partial | `internal/cli/fieldnorm.go`, `internal/cli/task_field_changes.go` |
| 3 Graph integrity | partial | `internal/cli/task.go`, `internal/storage/sqlite.go`, `internal/core/dep_graph.go` |
| 4 Emit events | partial | `internal/storage/sqlite.go`, `internal/cli/task_field_changes.go`, `internal/core/state_updater.go` |
| 5 Capabilities | absent | `internal/core/identity.go`, `internal/cli/policy.go`, `docs/policies.md` |
| 6 Lifecycle gates | partial | `internal/core/workflow.go`, `internal/core/task.go`, `internal/core/track_workflow.go` |
| §5 Rejections | absent | `internal/cli/root.go`, `docs/exit-codes.md`, `internal/events/audit.go` |

## What tlc is

tlc is a Go CLI that keeps a ledger of tasks and tracks in a per-project
SQLite file (`.tlc/db.sqlite`), with a global registry for cross-project
references. Tasks move through a configurable state machine (default
`TODO`, `IN_PROGRESS`, `DONE`, `SKIPPED`), carry an assignee, tags, priority,
effort and `blocked_by` edges, and append an audit row to `task_logs` on every
lifecycle verb (`claim`, `unclaim`, `complete`, `reopen`, `skip`, `delete`).
Tracks group tasks and have their own lifecycle (`pending`, `active`,
`completed`, `abandoned`, `archived`). Recipes and flows are YAML procedures
that materialise into a track and its tasks and are then executed by a
dispatcher; they are governed through the task machine, not separately. A
kit/bus event hub and a CEL policy engine exist, but only parts of the CLI
reach them.

## tlc in AOP terms

- **Operational graph**: the project's `tasks`, `tracks` and `task_logs`
  tables plus the registry. Relations: `task --blocked_by--> task` (a JSON
  list in `tasks.meta`, cross-project via `tlc://` URIs), `task --track-->
  track` (`track_id`), `task --assigned_to--> actor` (a string, not an
  entity). Recipe runs add `recipe_runs`/`recipe_run_tasks` provenance.
- **Entity types**: `task` and `track`. Flows are not an entity with a
  lifecycle; a flow run is a set of tasks plus a ledger row.
- **Actor**: the string `core.GetCurrentUser()` returns
  (`internal/core/identity.go:25-43`): runtime profile, else the aps profile
  env var, else `TLC_USER`, else `git config user.name`, else `$USER`. It is
  self-declared and never authenticated. The policy engine resolves its own
  principal from `$USER` and a `KIT_POLICY_ROLE` env var
  (`internal/cli/policy.go:92-99`, `docs/policies.md`).
- **Capability**: none. Every actor may run every verb. The closest
  mechanisms are the delete policy (below) and kit's `--confirm=yes` gate on
  destructive verbs in a non-TTY (`internal/cli/confirm_bridge.go:3-13`),
  which is a confirmation, not a grant.
- **Lifecycle**: `WorkflowManager.ValidateTransition`
  (`internal/core/workflow.go:139-240`) over the rules
  `TODO -> {IN_PROGRESS, SKIPPED}`, `IN_PROGRESS -> {DONE, TODO, SKIPPED}`
  (`internal/core/domain_statemachine.go:106-109`); `DONE` and `SKIPPED` are
  terminal and `reopen --note` is the only sanctioned exit. Tracks:
  `internal/core/track_workflow.go:25-31`, no bypass. The bypass flags
  `--force` (`task update`) and `--no-verify` (`task complete`, `task skip`)
  are the absence of a gate: `workflow.go:173-182` returns `nil` when `force`
  is set, before the rule lookup, with no check on who asked.
- **Operation context**: one CLI invocation (one process). tlc does not
  declare one; this binding assumes it so a trace can be judged.

## Law 1 — Read before write

**Statement.** The system rejects a mutation of an existing entity unless the
actor read it within the current operation context.

**tlc today.** Every verb loads the row before mutating it
(`resolveTaskIDs`, `internal/cli/task_lifecycle.go:43-57`), so a blind write
is impossible by construction, but nothing checks that the *actor* read it,
and the write carries no freshness predicate:
`internal/storage/task_codec.go:165-170`:
> `"UPDATE tasks SET "+taskUpdateSet+" WHERE id = ? AND project_id = ?"`

A row changed between the load and the write is overwritten without a
rejection. `tlc task claim` sets the assignee unconditionally
(`task_lifecycle.go:63-65`). The one compare-and-set is
`SQLiteStorage.ClaimTask` (`internal/storage/task_claim.go:19-35`), used by
the recipe executor, not by the CLI verb; `TaskService.ClaimTask` refuses
"already claimed by" (`internal/core/service.go:180-182`) but the CLI does not
call it.

**Verdict: partial.** Gap: add a version or `updated_at` predicate to
`updateTaskInTx` and surface the miss as a `conflict` rejection.

## Law 2 — Validate schema before mutation

**Statement.** Mutations with unknown fields, wrong types, values outside an
enumeration or missing required fields are rejected before application.

**tlc today.** Status, effort and priority are normalised against closed
lists on create and update (`internal/cli/task_create.go:314-331`,
`internal/cli/task_field_changes.go:184-187,218-221,238-241`); the title is
required (`task_create.go:145`); fields are CLI flags, so unknown fields
cannot be sent. The refusal is prose (`internal/cli/fieldnorm.go:281-283`):
> `invalid priority %q: must be one of %s`

It names the field and the allowed values but as text, and it exits 1: the
`domain.ErrValidation` wrap is not mapped to a code
(`internal/cli/root.go:799-847`).

**Verdict: partial.** Gap: emit the §5.1 fields (`schema`, the field name,
the allowed values, the offending value) instead of a sentence.

## Law 3 — Preserve graph integrity

**Statement.** No relation to a missing entity, no cycle where the schema
forbids it, deletions apply a declared detach/restrict/cascade rule.

**tlc today.** `--add-blocked-by` resolves every target before writing the
edge (`internal/cli/task.go:347-395`, applied at
`task_field_changes.go:270-275` and `task_create.go:363-368`); a missing
target is refused. Track delete is `restrict`: it fails while tasks are
linked (`internal/core/track_service.go:202`, story 070 scenario 9). The
rest is open: no cycle check runs at edge creation, cycles are only detected
when a graph is rendered or executed (`internal/core/dep_graph.go:69-110`,
callers `track_show.go:81`, `track_execute.go:270`); `DeleteTask` removes
the row and nothing else (`internal/storage/sqlite.go:622-640`), so other
tasks keep a dangling `blocked_by` entry. The operator guide also records
that cross-project edge forms silently fail or drop the edge
(`~/.agents/guides/tools/tlc.md:29-57`).

**Verdict: partial.** Gap: run `DepGraph` cycle detection inside
`--add-blocked-by` and detach inbound `blocked_by` entries in the delete
transaction.

## Law 4 — Emit an event for every mutation

**Statement.** Every accepted mutation emits a structured event before
success is returned; partial emission is non-conformant.

**tlc today.** Lifecycle verbs write the task row and a `task_logs` row in
one transaction (`internal/storage/sqlite.go:272-299`, funnelled through
`saveTaskWithLog`, `internal/cli/task.go:228-250`). The row has actor,
entity, action and timestamp, which satisfies §6.1 for those verbs; a
delete writes a `DELETED` row that survives the cascade
(`internal/cli/task_update.go:335-350`, migration v15). Emission stops
there. A field-only `task update` writes no log row unless `--note` is given
(`task_field_changes.go:459-462`); the guide records `--note` itself being
dropped without a status change (`tlc.md:218-232`, verified 2026-08-03; the
HEAD code has `addUpdateNoteLog`, untested here). No CLI verb publishes on
kit/bus: the only publishers are the HTTP server
(`internal/cli/serve_routes_task.go:290,477,529`) and agent runs, where
`internal/core/state_updater.go:237`:
> `_ = u.bus.Publish(ctx, bus.NewEvent(bus.Topic(topic), "tlc", evt))`

swallows the error, and `docs/bus-topics-spec-0.1.md` §5 states "publish is
best-effort ... event may be lost". The list view reads a materialisation
that `complete` does not refresh (`tlc.md:179-193`): one consumer already
misses events. `task create --dry-run` persists the row (`tlc.md:164-166`).

**Verdict: partial.** Gap: route every write, field edits and deletes
included, through `UpdateTaskWithLog` and publish from that transaction (an
outbox), never after it.

## Law 5 — Act within declared capabilities

**Statement.** At each action the system checks that the actor holds the
required capability; revocation takes effect on the next request.

**tlc today.** There is no capability model. The actor is whatever string
the environment yields (`identity.go:25-43`), roles come from an env var the
actor sets itself, and the only governance rule that fires is
`delete-requires-note` on the `pre_persisted` topic
(`internal/config/policies_default.yaml`, published at
`task_update.go:304,373-389`). `docs/policies.md` is explicit that
`kit.runtime.state.pre_transitioned` "is not published by tlc yet", so a
transition rule written in policy YAML never fires.

**Verdict: absent.** Gap: bind the principal to an authenticated aps
profile, publish `pre_transitioned` from `TransitionWithWorkflow`, and keep
a grant table the policy engine checks on every verb.

## Law 6 — Respect lifecycle gates

**Statement.** Undeclared transitions are rejected; declared ones require
their capability.

**tlc today.** The state machine is real. Undeclared moves are refused with
the allowed set named (`workflow.go:235-240`, message in
`internal/core/task.go:15-24`); terminal states are immutable and `reopen`
demands `--note` (`workflow.go:154-182`, `internal/cli/errors.go:98-100`);
tracks have business guards and no bypass at all
(`track_workflow.go:44-100`). Then the gate opens for anyone who asks:
`workflow.go:173-182`:
> `if force { return nil }`

`--force` on `update` (`task_update.go:432`, threaded as `StatusForce` at
`task_field_changes.go:195-196`) and `--no-verify` on `complete` and `skip`
(`task_lifecycle.go:420,574`, `task_lifecycle_block.go:372`) pass that flag
with no check of who the actor is. The refusal text itself advertises the
bypass ("use --force to bypass"), the log row written for a forced move
carries no marker that it was forced (`task.go:55-63`), and the bus payload
field `payload.force` is "not yet published" (`docs/policies.md`). No
transition declares a capability.

**Verdict: partial.** Gap: make bypass a capability
(`task.transition.force`) checked at action time, record it in the log row,
and reject the flag for actors without it.

## Rejection semantics

tlc refuses with a Go error rendered by the kit envelope as a class and a
sentence, plus an exit code (`docs/exit-codes.md`, `root.go:799-847`):
`NOT_FOUND: task T-9999 not found; run 'tlc task list' ...` (exit 3),
`Error: policy "delete-requires-note" denied: deleting a task requires
--note explaining why` (exit 4), `cannot transition task from TODO to DONE:
transition not allowed by state machine; valid transitions from TODO:
[IN_PROGRESS SKIPPED]; use --force to bypass` (exit 4 via `update
--status`, exit 1 via `complete`, where the error is stringified into "some
tasks failed", `task_lifecycle.go:429,446`).

Against the four AOP fields: the exit class is a coarse `rejection_type`
(3 is `not_found`, 5 is `permission`, 4 blends `conflict` and
`lifecycle_gate`); `check` has no equivalent, the policy name being the
nearest; `required` is folded into the prose hint; `actor_had` is absent.
No refusal is logged: a policy denial returns before any write
(`task_update.go:304-309`), a state-machine refusal is an error string, and
the audit subscriber excludes the pre-transition topic on purpose
(`internal/events/audit.go:62-70`, "what happened, not what was
attempted-but-vetoed"). Governance rejections therefore leave no audit entry,
which §5.3 requires.

## Closing

tlc may not claim AOP conformance today: Law 5 and the rejection schema are
absent, and the state machine has an unguarded bypass. The shortest path is
one seam, `TransitionWithWorkflow` plus `saveTaskWithLog`: publish
`pre_transitioned` there with the actor and the `force` flag, let the policy
engine answer with a typed rejection written to `task_logs`, and treat
`--force`/`--no-verify` as a capability that engine checks. That closes Laws
5 and 6 and the audit half of §5 in one change; the freshness predicate (Law
1), cycle and detach rules (Law 3) and the field-edit log row (Law 4) are
each a local fix behind it.
