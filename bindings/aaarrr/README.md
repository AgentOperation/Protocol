# AOP binding: AAARRR

Mapping of AAARRR (the marketing stack) to the six laws of the Agent
Operation Protocol, AOP v0.5 spec with the v0.6 trace format. Evidence is
cited as `path:lines` in the AAARRR repository at commit `f6838457`
(branch `next`). Verdicts follow the spec: `enforced`, `partial`, `absent`.

| Law | Verdict | Evidence |
|-----|---------|----------|
| 1 Read before write | absent | `apps/cms/src/lib/lead-capture.ts` (server reads, no actor precondition) |
| 2 Validate schema | partial | `apps/cms/src/lib/error-envelope.ts`, `apps/api/internal/service/analytics.go` |
| 3 Graph integrity | partial | `ee/apps/cms/migrations/20261023_093339_brand_sites.ts`, `ee/apps/cms/brands/access.ts` |
| 4 Emit events | partial | `adapters/marketing-lineup/store/store.go`, `apps/cms/src/lib/outbox.ts` |
| 5 Capabilities | partial | `packages/principal/principal.go`, `ee/apps/cms/brands/roles.ts` |
| 6 Lifecycle gates | partial | `apps/cms/src/lib/consent-lock.ts`, `apps/cms/src/collections/Pages.ts` |
| Rejection semantics | partial | `packages/go/apierror/apierror.go`, `apps/cms/src/lib/audit-line.ts` |

## What AAARRR is

AAARRR is a self-hosted marketing stack for brands: a Go analytics API
that ingests tracked events, identifies, flag exposures and waitlist
signups and publishes them to Kafka as CloudEvents; a Payload CMS as the
control plane (tenants, projects and their keys, pages, leads, consent
configuration, memberships), scoped per brand in the enterprise edition;
a waitlist service and a consent proof log, each with a transactional
outbox that one relay publishes to `<domain>.events`; and adapters to
analytics, email, social and flag tools. Every service verifies the same
key records and tenant id rule (`docs/technical/API-KEYS.md`, `EVENTS.md`).

## AOP terms in AAARRR

| AOP term | AAARRR |
|----------|--------|
| Operational graph | The CMS database (tenants, projects, pages, leads, consent configs, memberships, invites), the waitlist schema (entries, subjects, bindings) and the consent proof log; the Redis key store mirrors project and service keys |
| Actor | A **principal**: a signed-in `member` (console session or device token), a brand's `project-key` (`pk_live_`), or a stack `service` key (`sk_live_`, bound to a brand or global). `packages/principal/principal.go:32-40` |
| Entity | Tenant (brand, id = slug), project and its key rows, page, lead, consent record (`metadata.consentHistory[]` on a lead) and proof-log row, waitlist entry, membership, invite |
| Capability | A key **scope** (`events:write`, `leads:read`, `consent:erase`, `waitlist:admin`, `posts:approve`, ...) or a member **role** in a brand (`viewer` < `editor` < `owner`) plus the global `admin` user role. Owner-granted scopes may be added only by the brand owner or an admin |
| Lifecycle | Page `status` draft/published; tenant `status` active/suspended/archived; consent record `pending` → `confirmed`/`superseded`, `confirmed` → `withdrawn`; waitlist entry pending/joined/admitted/left; project key issued/sealed/revoked |
| Event | A CloudEvents 1.0 envelope on Kafka: `analytics.events` published directly by the API, `lead.events`, `consent.events`, `identity.events` through the outbox relay |

## Law 1: Read before write

**Statement.** An actor must read the current state of an entity before mutating it; a write without a prior read in the operation context is rejected.
**AAARRR today.** Nothing tracks what an actor has read. A member or key
updates a document with one `PATCH /api/<collection>/{id}` and nothing
asks for a prior `GET`; no `If-Match`, `ETag` or version precondition
exists in `apps/cms`, `ee/apps/cms` or `apps/api`. Where the server reads
before it writes, that is the server's read, not the actor's: lead
capture finds then updates (`apps/cms/src/lib/lead-capture.ts:255-290`),
confirmation loads the pending record first (`lead-capture.ts:384-408`,
`486-510`). The one stale-write defence is the append-only guard on lead
consent, `409` on a rewrite (`apps/cms/src/lib/consent-lock.ts:114-118`):

> `if (problem) throw new APIError(\`Lead consent is append-only: ${problem}.\`, 409)`

It guards one field for correctness; it is not a read requirement.

**Verdict: absent.** Closing it: require a version precondition
(`If-Match` on `updatedAt`, or a `version` field) on every collection
update and endpoint mutation, answered `409` with `check` `law1.read_before_write`.

## Law 2: Validate schema before mutation

**Statement.** Mutations must conform to the declared schema; type mismatches, missing required attributes and invalid relation targets are rejected before application with a structured error naming the field.
**AAARRR today.** Collection writes go through Payload's field validation
(required, select options, relationship id type, unique per tenant); a
failure is `400 VALIDATION_FAILED` with `details[{field, issue}]`
(`apps/cms/src/lib/error-envelope.ts:35-42`, `54-61`). The Go API checks
every field before publishing: a missing event name, a non-RFC 3339
timestamp or a malformed id is `400` naming the field
(`apps/api/internal/service/analytics.go:121-142`); a client may publish
only `analytics.*` and `client.*` types
(`apps/api/internal/cloudevent/cloudevent.go:60-72`); signups refuse
unknown fields (`docs/technical/WAITLIST.md`, "Request"); consent topics
are checked against the brand's (`apps/cms/src/lib/lead-capture.ts:203-220`).

The gap: `leads.metadata` is a Payload `json` field with no declared
shape (`apps/cms/src/collections/Leads.ts:64-74`); only its consent part
is checked, by code (`consent-lock.ts:51-106`); `waitlistSignups` is
free-form. Relationship fields are checked for id *format* only (Payload
`fields/validations.js:594-612`); existence is left to the database (Law 3).

**Verdict: partial.** Closing it: declare a JSON schema for
`leads.metadata` (consent record, current consent, waitlist signups) and
validate it in `beforeValidate`.

## Law 3: Preserve graph integrity

**Statement.** No orphaned entities, dangling relations or prohibited cycles; relation targets must exist; deletions cascade atomically by declared rules.
**AAARRR today.** Brand scoping is enforced at write time: a document
cannot be created in or moved to a brand the actor holds no role in
(`ee/apps/cms/brands/access.ts:86-105`); a tenant slug never changes
(`ee/apps/cms/collections/Tenants.ts:57-63`) and stays reserved after
deletion (`ee/apps/cms/brands/slugs.ts`); suspending a tenant deletes its
projects' key records (`Tenants.ts:41-42`); key rows cascade with their
project (`ee/apps/cms/migrations/20261023_084528_tenancy.ts:64-65`); the
relay dead-letters rows whose type columns disagree
(`adapters/events-kafka/src/relay.ts:38-49`). No relation is
self-referential, so cycles cannot arise.

The gaps: target existence is left to the foreign key, so a dangling id
surfaces as a database error, not a structured `not_found`; and
brand-scoped tables are `ON DELETE set null`
(`ee/apps/cms/migrations/20261023_093339_brand_sites.ts:80-81`):

> `ALTER TABLE "pages" ADD CONSTRAINT "pages_tenant_id_tenants_id_fk" ... ON DELETE set null`

so deleting a tenant (admin-only, outside the documented erasure flow)
leaves pages, leads, memberships and invites without a brand.

**Verdict: partial.** Closing it: `restrict` on brand-scoped foreign keys
(deletion only through `BRAND-ERASURE`) and a `404`-class rejection when a
relationship names a document that does not exist.

## Law 4: Emit events for every action

**Statement.** Every accepted mutation emits a structured event identifying actor, entity, action and time, before the success response.
**AAARRR today.** Where it is enforced, it is enforced well. A signup
writes its `lead.identified` outbox row in the transaction that creates
the entry, before `Commit` (`adapters/marketing-lineup/store/store.go:487-497`):

> `INSERT INTO outbox (aggregate_type, aggregate_id, event_type, payload) VALUES ($1, $2, $3, $4)`

A consent decision inserts its proof row and emits
`consent.preference.updated` in one transaction
(`adapters/consent-local/src/proof.ts:548-576`); lead confirmation
writes the same event in the confirming transaction
(`apps/cms/src/lib/lead-capture.ts:486-515`); user changes write
`identity.user.*` (`apps/cms/src/lib/identity-events.ts:56-72`); the
outbox helper refuses to run outside a transaction (`outbox.ts:47-55`).
Track, identify and exposures publish synchronously; a failed publish is
`503`, never a success (`apps/api/internal/service/analytics.go:177-182`,
`features.go:422-426`).

The gaps: `writeOutbox` has three call sites in the whole CMS. Pages,
tenants, projects and key rows, memberships, invites and consent
configurations change with no event (key changes get a log line,
`audit-line.ts`). A lead created in the CMS emits only a best-effort
analytics `leads.created` after commit (`apps/cms/src/collections/Leads.ts:78-83`);
the pending consent record emits nothing, the signup's event being
written by the waitlist service before the lead exists (`WAITLIST.md`,
"`lead.identified` from a signup"). Events name tenant, project, subject
or user (`cloudevent.go:103-106`), but CMS-authored events carry no
acting member or key (`identity-events.ts:33-46`, `lead-capture.ts:324-349`).

**Verdict: partial.** Closing it: one `afterChange`/`afterDelete` outbox
hook on every brand-scoped collection, with `auditActor(req)` in the
envelope.

## Law 5: Act within declared capabilities

**Statement.** Capabilities are checked at action time, not cached from session start; a revoked capability takes effect on the next request; rejections name the missing capability.
**AAARRR today.** Every request verifies its key against the store and
checks the route's scope, with no session cache
(`packages/principal/principal.go:192-232`, `240-252`;
`apps/api/internal/middleware/projectkey.go:31-44`). The tenant comes
from the key; a header or body tenant may only repeat it
(`apps/api/internal/service/analytics.go:98-109`,
`apps/api/internal/tenant/tenant.go:125-128`); a global service key is
refused where the brand comes from the key (`principal.go:248-250`).
Revocation deletes the record, so the next request is `401`; a scope
removed from a key row is "refused on the next call" (`API-KEYS.md`).
Members' roles are read from memberships per request
(`ee/apps/cms/brands/roles.ts:51-71`) and applied per operation
(`brands/access.ts:44-76`); owner-granted scopes cannot be minted by
lesser members or keys (`ee/apps/cms/collections/Projects.ts:90-102`).

The gap is the rejection: `403 PROJECT_KEY_SCOPE` says (`principal.go:167`):

> `errScope = &Error{CodeScope, http.StatusForbidden, "API key does not allow this operation."}`

and a Payload collection refusal is a bare `403 FORBIDDEN`
(`error-envelope.ts:38`). Neither names the scope or role required, nor
what the actor held.

**Verdict: partial.** Closing it: add the required scope or role (the
OpenAPI `x-scopes` already carries it) and the key's scopes to the
refusal's `details`.

## Law 6: Respect lifecycle gates

**Statement.** A declared state machine per entity type; each transition declares a required capability; undeclared transitions are rejected.
**AAARRR today.** Lead consent records have a real machine: `pending`
may only stay pending or become `confirmed` or `superseded`; confirmed,
superseded and withdrawn records never change; the current consent must
be backed by a record (`apps/cms/src/lib/consent-lock.ts:19-20`, `75-79`,
`409` on violation). Its gate is `systemOnly` field access: only server
code moves a record, the actor's capability being the token. Tenant
`status` is an admin-only field (`ee/apps/cms/collections/Tenants.ts:65-76`)
and membership roles move under owner rules
(`ee/apps/cms/collections/Memberships.ts:23-50`): role gates on a field,
not declared transitions (`archived` → `active` is allowed). Pages have
no gate: `status` is a plain select (`apps/cms/src/collections/Pages.ts:53-64`),
any editor sets either value in either direction
(`ee/apps/cms/collections/Pages.ts:21-23`), and no capability
distinguishes publishing from editing.

**Verdict: partial.** Closing it: a transitions table for pages
(`draft → published` requiring a publish capability held by owners,
`published → draft` declared explicitly) enforced in `beforeChange`.

## Rejection semantics

Every refusal is structured and never silent. The API answers
`{"error":{"code","message","details":[{"field","issue"}],"request_id"}}`
(`packages/go/apierror/apierror.go:87-100`); the CMS adds the same
envelope to every Payload error next to Payload's own `errors[]`
(`apps/cms/src/lib/error-envelope.ts:14-29`); gRPC maps the status to a
code with the message only (`apps/api/internal/apierr/apierr.go:28-45`).

| AOP field | AAARRR |
|-----------|--------|
| `rejection_type` | none; derivable from the code family: `PROJECT_KEY_SCOPE`/`_TENANT`/`_CHANNEL`, `FORBIDDEN`, `TENANT_ID_MISMATCH` (403) → permission/capability; `VALIDATION_FAILED`, `TENANT_ID_INVALID`, `*_INVALID` (400) → schema; `NOT_FOUND`, `EXPERIMENT_NOT_FOUND` (404) → not_found; `IDEMPOTENCY_KEY_IN_USE` (409), consent append-only (409), `IDEMPOTENCY_KEY_REUSED`, `VARIATION_MISMATCH` (422) → conflict; no `lifecycle_gate` or `aop_law` exists |
| `check` | `error.code` |
| `required` | `error.message` prose, or `details[].issue` for schema; never the capability name |
| `actor_had` | none |

Governance refusals do not reach an audit log. `auth-events` holds
sign-in, lockout, two-factor and device events only
(`apps/cms/src/collections/AuthEvents.ts:6-18`); `auditLine` logs
privileged *successes* (`apps/cms/src/lib/audit-line.ts:12`); a refused
key is one warning with the code, no actor or entity
(`apps/cms/src/auth/keys.ts:78`); a Payload `Forbidden` is not logged;
the Go API writes the refusal to the response and nothing else
(`middleware/projectkey.go:36-39`).

**Verdict: partial.**

## Can AAARRR claim AOP conformance?

No. Conformance needs all six laws plus the rejection semantics; today
one law is absent (1), five are partial and governance refusals are not
audited. Shortest path, smallest first: a rejection adapter mapping
`error.code` to the four fields and writing every 403 to an audit
collection (§5, Law 5); an outbox hook on every brand-scoped collection
(Law 4); a page transitions table (Law 6); a version precondition on
updates (Law 1); `restrict` foreign keys with a structured not-found
(Law 3); a schema for `leads.metadata` (Law 2). `trace.jsonl` is
hand-written from this documented behaviour so that `aop check` reports
these gaps; it is not evidence of conformance.
