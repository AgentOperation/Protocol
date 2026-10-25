# RFC process

How a change to the Agent Operation Protocol is proposed, discussed and
decided. This file is the process; `CONTRIBUTING.md` is the style and the
mechanics; `DECISIONS.md` is the log of what was decided and why.

## 1. What needs an RFC

| Change | Path |
|--------|------|
| Typo, broken link, formatting | pull request, no issue |
| Errata: the text says something it did not mean (contradiction, ambiguity) | issue labelled `errata`, then PR |
| Clarification without behaviour change | issue labelled `rfc`, 7-day comment period |
| New normative text, changed semantics, new rejection type, trace-format change | issue labelled `rfc`, 14-day comment period |
| Adding, removing or weakening a law | issue labelled `rfc` and `breaking`, 30-day comment period, new major version |
| A binding or an implementation listing | issue from the `implementation` template, no comment period |

## 2. Writing an RFC

Open an issue with the `rfc` template. It asks for:

1. **Problem**: what is wrong, missing or ambiguous, quoting the section (§)
   it concerns.
2. **Proposed text**: the exact change, as a diff or as the new paragraph.
3. **Rationale**: why the protocol is more correct, clearer or more useful
   with it.
4. **Impact**: which conformant systems or traces break, and what the
   migration is. "None" is an answer; a missing answer is not.
5. **Checker**: whether `aop check` must change, and how a trace shows the
   new rule.

An RFC without a proposed text is a discussion: start it as one and come back
with text.

## 3. Discussion and decision

- A maintainer acknowledges the issue within 7 days, labels it, and states
  the comment period's end date in a comment.
- Anyone may comment. Comments that cite a section and propose words are
  weighed more than opinions.
- At the end of the period a maintainer writes a **disposition** comment:
  accepted, accepted with changes (listed), deferred (to what), or declined
  (why). Every substantive comment is answered in that disposition.
- Accepted: the author or a maintainer opens the PR with the text, a
  `CHANGELOG.md` entry, the `DECISIONS.md` entry, and the checker change when
  §2 item 5 said one is needed. Merged by a maintainer after review.
- Declined or deferred issues stay open for 30 days for appeal, then close.

Maintainers are listed in `README.md`. While the protocol is a draft (v0.x)
there is one maintainer and decisions are theirs; the disposition comment is
the accountability.

## 4. Versions

`MAJOR.MINOR`, no patch level. A minor version collects accepted RFCs and
ships as a new directory (`v0.7/`) with the previous one left in place.
Nothing is edited in a published version except typos and broken links. The
stability table (§9 of the spec) says which sections may change in a minor
version.

## 5. Where the record lives

| Record | Place |
|--------|-------|
| Proposal and discussion | the GitHub issue |
| Decision and reasons | `DECISIONS.md` (one entry per accepted or declined RFC) |
| Text change | the version directory and `CHANGELOG.md` |
| Checker change | `check/` with a fixture in `traces/` named for the rule |
