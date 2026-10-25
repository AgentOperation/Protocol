# Changelog

## Versioning Policy

### Lifecycle stages

| Stage | Meaning |
|-------|---------|
| **Draft** | Under active development; may change without notice |
| **Candidate** | Feature-complete; community review period; breaking changes unlikely |
| **Stable** | Frozen; only additive changes or errata |

Versions use `MAJOR.MINOR` (no patch level for a spec).

### Breaking vs additive

**Breaking** — requires a new MAJOR version:
- Adding a new mandatory law
- Changing the normative text of an existing law in a way that invalidates previously-conformant systems
- Removing a law
- Changing the meaning of a core term (actor, graph, capability, lifecycle gate)

**Additive** — MINOR increment, no conformance break:
- Clarifying normative language without changing behavior
- Adding informative examples, guidance, or annexes
- Adding optional extension points
- Errata / editorial corrections

### Community input

1. Proposals arrive as GitHub Issues (discussion) or PRs (concrete text).
2. Significant changes collect a minimum 14-day comment period before promotion to Candidate.
3. Maintainer(s) incorporate feedback and note disposition in the issue/PR before merging.
4. CHANGELOG entry required for every MINOR or MAJOR increment.

---

## v0.6 — Draft (2026-10-25)

Added before publication (same day): §5.4 precedence of the capability check
over existence and other non-governance checks (the checker had enforced the
opposite order and graded the leak as conformant; fixtures
`violation-law5-before-not-found` and `conformant-law5-precedence`); §1.4
names the principal as the actor behind an admitted agent; Annex B maps the
four fields to RFC 9457 and 12fc Factor 4; README relates PACT and 12fc.

Additive (MINOR). Sections numbered; RFC 2119 keywords; the governed system is
the subject of every law (v0.5 mixed actor and system); §1.2 states why the
six laws are one contract; §7 replaces "Claiming Compliance" and "Compliance
Levels" with conformance by trace, the `aop check` reference checker, bindings
with per-law coverage, and the badge rule (badge only with a passing trace);
§9 stability table; Law 3 names deletion rules and the acyclic declaration;
Law 6 drops the "reversible" flag (declare the reverse transition); rejection
types gain a governance column and optional `rate_limit`. New normative
document `v0.6/trace-format.md`. No law statement changed in meaning.

Process: `RFC-PROCESS.md`, `DECISIONS.md`, issue templates, `LICENSE`
(CC BY 4.0, text) and `LICENSE-CODE` (MIT, checker and traces). The v0.5
reference to a reference implementation (OKL, "AOP v1.0") is withdrawn: none
is named.

## v0.5 — Draft (2026-03-12)

Initial public draft. Defines the six laws, conformance requirements, rejection
semantics, and compliance badge guidance.

**Scope:** behavioral laws for actors operating in shared operational graphs.
**Status:** open for community feedback; all sections subject to change.
