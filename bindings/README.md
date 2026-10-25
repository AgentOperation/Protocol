# Bindings

A binding maps one system's own primitives to the terms of the Agent
Operation Protocol and records, law by law, whether the system enforces it.
It is the honest state of one system and the shortest path to conformance. It
is not a conformance claim (spec §7.4): only a system with all six laws, §5
and §6 enforced, shown by a passing trace, claims conformance.

## Directory shape

```
bindings/<system>/
  README.md        the mapping and the coverage table (see below)
  manifest.json    machine-readable coverage, read by the implementations page
  trace.jsonl      a conformance trace; captured, or hand-written and saying so
```

`<system>` is a lowercase slug. One directory per system; a system with
several editions or deployments uses one directory and says so in the README.

### README.md

1. What the system is, one paragraph.
2. The mapping: what is the operational graph, who are the actors, what are
   entities, capabilities, lifecycle states and the operation context in this
   system.
3. One subsection per law: the statement, how the system enforces it today
   with a file path and line range (quote at most two lines), the verdict
   `enforced`, `partial` or `absent`, and for the last two the sentence that
   says what would close the gap.
4. Rejection semantics: what the system returns on refusal against the four
   fields of §5.1, and whether governance refusals reach an audit log.
5. A coverage table at the top (law, verdict, evidence) and a closing line
   saying whether the system may claim conformance today.

### manifest.json

```json
{
  "system": "tlc",
  "version": "<commit or release the binding describes>",
  "aop": "0.6",
  "coverage": {
    "law1": "absent", "law2": "partial", "law3": "partial",
    "law4": "absent", "law5": "absent", "law6": "partial",
    "rejections": "partial"
  },
  "claim": "none",
  "evidence": "README.md",
  "trace": "trace.jsonl",
  "hand_written": true,
  "maintainer": "name or handle to credit"
}
```

`claim` is `none` or `conformant`. `conformant` requires every coverage
value `enforced`, `hand_written: false`, and `aop check` exit 0 on the trace.

### trace.jsonl

Per `v0.6/trace-format.md`. A hand-written trace starts with a `note` record
that says so, with the date; it documents intent. A captured trace is
evidence. In both cases the trace shows what the system does, including the
mutations it accepts that a law says it should reject: the point of the
binding is that `aop check` reports the gaps.

## Pull request checklist

- [ ] Directory, README, manifest and trace present, names as above
- [ ] Every law has a verdict and a file reference in the system's code or docs
- [ ] The trace parses: `go run ./cmd/aop check bindings/<system>/trace.jsonl` exits 0 or 1, never 2
- [ ] A hand-written trace says so in its first record
- [ ] `claim` is `none` unless every law is `enforced` and the trace is captured and passes
- [ ] The maintainer named in the manifest agreed to be listed
- [ ] `implementations.md` gained a row (maintainers do this at merge if you prefer)

The maintainers answer within a week and credit the author on the
implementations page. Updating a binding when the system changes is a pull
request like any other.
