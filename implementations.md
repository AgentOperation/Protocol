---
title: Implementations and bindings
---

# Implementations and bindings

Systems that have mapped themselves to AOP. A **binding** records coverage per
law with evidence; a **conformant** system enforces all six laws, the
rejection rules and the event rules, shown by a captured trace that passes
`aop check`. The distinction is the point: readers can see where each system
stands.

To be listed, open an issue with the "List my implementation or binding"
template, or send a pull request following `bindings/README.md`. Listings are
answered within a week and credit the maintainer.

## Conformant systems

None yet. The checker and the trace format are new in v0.6; the first
captured traces are expected from the bindings below.

## Bindings

| System | What it is | Version described | 1 | 2 | 3 | 4 | 5 | 6 | §5 rejections | Trace | Binding |
|--------|------------|-------------------|---|---|---|---|---|---|---------------|-------|---------|
| aaarrr | marketing stack: CMS, Go API, outbox and Kafka events | `f6838457` | A | P | P | P | P | P | P | hand-written, 10 violations | [bindings/aaarrr](https://github.com/AgentOperation/Protocol/tree/main/bindings/aaarrr) |
| tlc | task, track and flow CLI with a task state machine | `0c3f479` | P | P | P | P | A | P | A | hand-written, 9 violations | [bindings/tlc](https://github.com/AgentOperation/Protocol/tree/main/bindings/tlc) |
| ctxt | knowledge capture and context tool with capability checks and an event bus | `next@795af1ba` | A | P | P | P | E | P | P | hand-written, 10 violations | [bindings/ctxt](https://github.com/AgentOperation/Protocol/tree/main/bindings/ctxt) |

Legend: E enforced, P partial, A absent. Cells come from each binding's
`manifest.json`; the violation count is `aop check` on its trace on 2026-10-25
(hand-written traces, so the count measures documented behaviour, not a run).

These three are our own systems, bound first so that the format was tried on
real code before anyone else was asked to. None of them claims conformance
today; each README ends with the shortest path to it.
