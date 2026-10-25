---
title: AOP v0.6 conformance badge
---

# AOP v0.6 conformance badge

A system displays this badge only with a link to a passing conformance trace
and the `aop check` version used (spec §7.5). The badge links to the trace,
not to this page.

```markdown
[![AOP v0.6 conformant](https://img.shields.io/badge/AOP-v0.6%20conformant-blue?style=flat-square)](<link to your trace or CI run>)
```

What the badge asserts: the system enforces all six laws (§4), returns the
four rejection fields and audits governance rejections (§5), emits an event
for every accepted mutation before answering (§6), and a captured trace of it
passes `aop check` with exit 0.

A system that enforces some of the laws does not display the badge; it
publishes a binding with its coverage (§7.4) and is listed on the
[implementations](../implementations) page.
