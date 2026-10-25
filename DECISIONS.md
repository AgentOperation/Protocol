# Decision log

One entry per decision that shaped the protocol or its process. Newest first.
Format: date, decision, reasons, alternatives considered, where it landed.

## 2026-10-25 — Law 5 is evaluated before existence

**Decision.** When the capability check fails, it is the only acceptable
rejection; `not_found` reaches only actors holding the read capability.
**Reasons.** A peer review against PACT §13.4 (no disclosure of resource
existence in refusals) found the checker evaluating existence first, which
made the correct `capability` answer a violation and the leaking `not_found`
conformant.
**Alternatives.** Leave it to deployments: rejected, the checker would keep
mandating the leak.
**Landed.** v0.6 §5.4, trace-format §4, `check/laws.go`, two fixtures.

## 2026-10-25 — v0.6: the system is the subject

**Decision.** Every law constrains the governed system; actors are the parties
it accepts or rejects. Conformance is a property of a system.
**Reasons.** v0.5 wrote "an actor must" in the statements and "the system
must reject" in the conformance clauses; Law 4's own example admitted the
non-conformant case was system behaviour. A protocol with two subjects cannot
be checked.
**Alternatives.** Keep actors as subject and define a separate "well-behaved
actor" certification: rejected, nothing can observe an actor's intent, only a
system's answers.
**Landed.** v0.6 §1.3, §4, §10.

## 2026-10-25 — No reference implementation is named

**Decision.** The spec names no reference implementation. Evidence of
conformance is a trace checked by `aop check`.
**Reasons.** v0.5 named OKL as the reference implementation of "AOP v1.0";
no such repository exists. A spec that points at vapourware loses the reader.
**Alternatives.** Build OKL first: months; the checker is days and tests the
text itself.
**Landed.** v0.6 §7; `cmd/aop`; `traces/`.

## 2026-10-25 — Bindings record coverage, not conformance

**Decision.** `bindings/<system>/` holds an honest per-law mapping
(`enforced`, `partial`, `absent`) with evidence and a trace; only a system
with all six enforced plus §5 and §6 may claim conformance.
**Reasons.** Our own systems (aaarrr, tlc, ctxt) each enforce some laws. A
coverage table says where each stands and what closes the gap; a tiered
badge would blur the contract.
**Alternatives.** Compliance tiers (bronze/silver/gold): rejected, the bundle
argument (§1.2) is that five of six is one open door.
**Landed.** v0.6 §7.4; `bindings/README.md`; `implementations.md`.

## 2026-10-25 — Trace format is JSON Lines with seven record types

**Decision.** `schema`, `grant`, `revoke`, `action`, `event`, `audit`, `note`;
sequential replay; verdicts violation, over-rejection, state divergence; exit
codes 0, 1, 2.
**Reasons.** Systems already have request logs and outboxes; a line-per-record
file is what they can produce without a client library. Over-rejection as
information keeps stricter systems conformant (§8).
**Alternatives.** OpenTelemetry spans (heavier, no schema and grant records);
a YAML document (not appendable from a log).
**Landed.** `v0.6/trace-format.md`.

## 2026-10-25 — Licences: CC BY 4.0 for text, MIT for code

**Decision.** The specification text stays CC BY 4.0 (as the v0.5 badge
claimed, now with the file); the checker, fixtures and workflows are MIT.
**Reasons.** Readers implement from the text and need attribution-only
terms; tooling needs a code licence that every project can vendor.
**Landed.** `LICENSE`, `LICENSE-CODE`.

## 2026-10-25 — Law 6 drops the "reversible" flag

**Decision.** A reverse move is a transition declared like any other.
**Reasons.** One mechanism instead of two; a checker needs only the
transition table.
**Landed.** v0.6 §4.6.

## 2026-03-12 — v0.5 initial public draft

Six laws, rejection semantics, compliance badge guidance. Decision record
reconstructed from the changelog; no separate log existed.
