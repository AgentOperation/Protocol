# aop check

Reference conformance checker for the Agent Operation Protocol. `aop check`
replays one or more conformance traces (JSON Lines, see `v0.6/trace-format.md`)
against its own model of the governed graph and reports every place where the
system's recorded answer differs from what the six laws and the rejection
semantics require.

## Install

Once a tag exists:

```sh
go install github.com/AgentOperation/Protocol/cmd/aop@latest
```

Until then, from a checkout:

```sh
go run ./cmd/aop check traces/conformant.jsonl
```

Standard library only; Go 1.26 or later.

## Usage

```
aop check [--format text|json] [--quiet] <trace.jsonl|dir>...
```

| Flag | Effect |
|------|--------|
| `--format text` | default: one line per finding, then a per-law summary table |
| `--format json` | stable schema: `files`, `findings[]`, `errors[]`, `summary` |
| `--quiet` | summary only (json: `findings` is empty) |

A directory argument expands to its `*.jsonl` files, sorted. Each trace is
replayed on a fresh model; the summary aggregates all of them.

### Verdicts

- **violation**: the system accepted what a law requires it to reject, emitted
  no (or a malformed, late or duplicate) event for an accepted mutation, or
  rejected without the four structured fields or without the audit record a
  governance rejection needs. State divergence (rejected for a different law or
  `rejection_type` than the one recorded) is reported as a §5 violation.
- **over-rejection**: the system rejected an action the laws would allow.
  Listed under `information`; never fails the run (AOP permits stricter
  systems).

### Output

```
$ aop check traces/violation-law1.jsonl traces/over-rejection.jsonl
violations
  traces/violation-law1.jsonl:5 seq=3 actor=user:jad op=update entity=issue:1 [Law 1] accepted but user:jad did not read issue:1 in ctx op-2 before update

information
  traces/over-rejection.jsonl:6 seq=4 actor=user:jad op=update entity=issue:1 [over-rejection] laws allow this update; rejected as rate_limit/writes.per_minute

law                      checks  violations  status
Law 1 read before write       2           1  FAIL
Law 2 validate schema         4           0  PASS
Law 3 graph integrity         5           0  PASS
Law 4 emit events             3           0  PASS
Law 5 capabilities            5           0  PASS
Law 6 lifecycle gates         0           0  PASS
§5 rejection semantics        1           0  PASS
information: 1 over-rejection
result: FAIL (1 violation in traces/over-rejection.jsonl, traces/violation-law1.jsonl)
```

JSON findings carry `file`, `line`, `seq`, `actor`, `op`, `entity`, `law`,
`class` (`violation` or `over-rejection`), `check`, `rejection_type` (when the
action was rejected) and `message`. `summary.laws[]` has one row per law with
`checks`, `violations` and `status`; `summary.exit_code` matches the process
exit code.

### Exit codes

| Code | Meaning |
|------|---------|
| 0 | pass: no violation (over-rejections allowed) |
| 1 | at least one violation |
| 2 | a trace could not be read: parse error, unknown record type, action on an undeclared entity type, duplicate or non-increasing `seq`; also usage errors |

## GitHub Actions

Fail the build when any trace under `traces/` carries a violation:

```yaml
jobs:
  aop-conformance:
    runs-on: ubuntu-latest
    steps:
      - uses: actions/checkout@v4
      - uses: actions/setup-go@v5
        with:
          go-version: '1.26'
      - run: go install github.com/AgentOperation/Protocol/cmd/aop@latest
      - run: aop check traces/
```

`aop check` exits 1 on violations and 2 on an unreadable trace, so the step
fails on either. Add `--format json > aop-report.json` and upload the file as
an artifact to keep the findings.

## Fixtures

`traces/` holds the fixtures the checker is tested against:

| Trace | Proves |
|-------|--------|
| `minimal.jsonl` | the minimal conformant trace of the format, section 5 |
| `conformant.jsonl` | every op and every law passing: cascade delete, declared reverse transition, correctly typed rejections with audits |
| `violation-law1.jsonl` to `violation-law6.jsonl` | one accepted action per law that the law requires to reject |
| `violation-rejection-fields.jsonl` | a rejection missing two of the four §5 fields |
| `violation-missing-audit.jsonl` | a governance rejection with no audit record |
| `violation-event-order.jsonl` | an event emitted after the next action |
| `over-rejection.jsonl` | a stricter system: passes with one information line |
| `unreadable-*.jsonl` | the exit-2 cases |
