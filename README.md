# Agent Operation Protocol (AOP)

[![AOP v0.6](https://img.shields.io/badge/AOP-v0.6%20draft-blue?style=flat-square)](https://agentoperationprotocol.org/v0.6/)
[![License: CC BY 4.0](https://img.shields.io/badge/text-CC%20BY%204.0-lightgrey?style=flat-square)](./LICENSE)
[![Code: MIT](https://img.shields.io/badge/code-MIT-lightgrey?style=flat-square)](./LICENSE-CODE)

**Six laws a system must enforce at its API boundary so that any actor, human
or agent, can act on a shared operational graph without breaking it.**

Status: v0.6 draft, open for comment through the [RFC process](./RFC-PROCESS.md).
No stable version yet; the stability of each section is stated in the spec
(§9). Published by [Idea Crafters](https://ideacrafters.com) under CC BY 4.0;
the checker and traces are MIT.

## The six laws

A conformant system:

1. **Read before write** — rejects a mutation of an entity the actor has not read in the current operation context.
2. **Validate schema before mutation** — rejects writes that do not match the declared schema.
3. **Preserve graph integrity** — rejects dangling relations, missing targets and forbidden cycles; deletes as the schema declares.
4. **Emit an event for every mutation** — before it answers success. No silent writes.
5. **Check capabilities at action time** — a revoked grant takes effect on the next request.
6. **Respect lifecycle gates** — no undeclared transitions, and each declared one needs its capability.

Rejections are typed and structured (four fields), governance rejections are
audited. Why these six are one contract and not six options: spec §1.2.

## Read the spec

- [v0.6](https://agentoperationprotocol.org/v0.6/) (current draft) · [trace format](https://agentoperationprotocol.org/v0.6/trace-format) · [changes from v0.5](https://agentoperationprotocol.org/v0.6/#10-changes-from-v05)
- [v0.5](https://agentoperationprotocol.org/v0.5/spec) (previous draft, kept as published)

## Check a system

Conformance is shown by a trace, not asserted. A system records what it was
told, what actors asked, how it answered and what it emitted
([trace format](./v0.6/trace-format.md)); `aop check` replays the trace
against the laws:

```sh
go run ./cmd/aop check traces/conformant.jsonl        # from this repository
go run ./cmd/aop check bindings/tlc/trace.jsonl       # a binding's trace: exit 1 lists its gaps
```

Exit 0: no violation. Exit 1: violations, one line each with the law and the
action. Exit 2: the trace could not be read. Details and a GitHub Actions
snippet: [cmd/aop/README.md](./cmd/aop/README.md). Fixtures that show each
law passing and failing: [traces/](./traces/).

## Implementations and bindings

A **binding** maps one system to AOP's terms and records coverage per law
with code evidence (`bindings/<system>/`, convention in
[bindings/README.md](./bindings/README.md)). We bound three of our own systems
first (aaarrr, tlc, ctxt); none claims conformance today, each shows its
shortest path. The list, and how to add yours, is on the
[implementations](https://agentoperationprotocol.org/implementations) page.

## Relation to adjacent standards

AOP is the behavioural layer at the graph's boundary. It sits above transport
and below application logic.

| Standard | Role | With AOP |
|----------|------|----------|
| MCP | tool connection and invocation | MCP connects an agent to tools; AOP says what the system behind a tool accepts |
| A2A | agent-to-agent messaging | A2A moves messages between agents; AOP governs each agent's actions on the shared graph |
| CloudEvents | event envelope | a fit for Law 4's events; not required |
| OAuth, OIDC | identity and grants | identity is established before AOP applies; Law 5 checks the grant at action time, whatever issued it |
| [PACT](https://github.com/hop-top/poly-pact) | admission of an agent at an existing gateway: who it acts for, with what declared purpose and evidence | typical placement: PACT admits the request, the system's authorization runs with the principal, AOP governs what that system then accepts; PACT grants no capability and AOP issues no admission |
| [12-Factor AI-enabled CLI](https://github.com/hop-top/spec-12fc) | how an agent-facing CLI behaves: structured errors, exit codes, idempotency, delegation safety | typical placement: the CLI is the tool an agent calls, the AOP system is what stands behind it; the two meet at the error envelope (Annex B) |

## Contributing

Proposals follow [RFC-PROCESS.md](./RFC-PROCESS.md); style and mechanics in
[CONTRIBUTING.md](./CONTRIBUTING.md); decisions and their reasons in
[DECISIONS.md](./DECISIONS.md). Issues: `rfc`, `errata`, `implementation`
templates. Maintainer: Jad Bitar ([@jadb](https://github.com/jadb)).
