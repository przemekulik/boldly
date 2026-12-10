---
name: new-adr
description: Write a new Architecture Decision Record (ADR) for Boldly in docs/adr/, or amend an existing one. Use when a significant decision is made: one that future code must follow and a later reader would ask "why is it like this?".
---

# Writing an ADR for Boldly

An ADR records one decision and why it was made. It is a log of reasons for a later reader, not a design document.

## Is it an ADR?
Write one when future code must follow the decision and a reader would ask "why?". Otherwise it belongs elsewhere:
- a decision already covered by an ADR: code only, or amend that ADR;
- planning (scope, order, what comes in which phase): `docs/PLAN.md` and GitHub issues;
- a before/after list of what changed: the commit message.

## Before writing
1. Read the ADRs and the parts of `docs/PLAN.md` that touch the same topic, also for later phases, and make the
   decision fit them. Name the later phase it must fit when one exists.
2. Use domain terms from `docs/glossary.md` unchanged.

## File
- Number: the highest number in `docs/adr/` plus one, four digits (`0012`).
- Name: `docs/adr/NNNN-title-in-kebab-case.md` (ADR 0004).

## Format
```markdown
# NNNN: Title

- Status: accepted
- Date: YYYY-MM-DD

## Context
The problem and the forces behind it, in plain words. What a reader needs to understand the decision.

## Decision
The rule, numbered when there are several parts. Each part says what we do and why.

## Consequences
What follows, good and bad: what becomes easy, what it costs, what later phases must do.
```

## Rules
- **One decision per ADR**; two topics make two ADRs.
- **Short**: one page, aim for under ~500 words. A longer draft usually holds two decisions.
- Record the rule and its reason, not before/after lists.
- Written for a reader new to the project: full sentences, each term explained once.
- Story rules from `AGENTS.md` apply to every example.
- Status while the user has not accepted it: `proposed`. Only the user changes it to `accepted`.

## Amending an ADR
Change the text in place and add to the status line what changed and when, e.g.
`- Status: accepted (amended 2026-11-26: trace_id following W3C Trace Context)`.
A decision that is reversed gets a new ADR; the old one becomes `superseded by NNNN`.
