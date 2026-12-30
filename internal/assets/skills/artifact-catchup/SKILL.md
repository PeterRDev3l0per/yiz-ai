---
name: artifact-catchup
description: "Bring every document up to date with what was built. Trigger: stale docs, drift, before moving work to main, poner al día documentos."
license: MIT
metadata:
  author: yiz-ai
  version: "1.0"
---

## When to run

- Before verified work moves to the main branch, or is delivered.
- When someone says that a document is stale, or a decision makes one false.

In an ordinary commit it is enough to search for what that change made false. Pure formatting needs nothing.

## Hard rules

- Correct only what the code, a test, a command run now or a decision of the owner proves. Never invent scope, behavior or completion.
- Do not create documents that nobody asked for, and do not rewrite what is already true.
- When two sources disagree, show both to the owner. Do not choose in silence.
- "Not found" is not "not affected": say which search proves it.
- Keep history. A log says what was true that day: add a line instead of changing an old one. Mark an old claim as historical next to the claim, not only at the top.
- Never write a state that the next step makes false, such as "pending merge". Write what will still be true afterwards: "finished on 2026-08-20".
- Generated documents are regenerated from their source, never edited by hand.
- This skill gives no permission to commit, merge or publish.

## Steps

1. **Take the change.** `git diff --stat <base>...HEAD` and its commits: list what changed in behavior, names, commands, options, counts, data, permissions and decisions.
2. **List the documents.** Run `git ls-files` once and place what exists in the table below. Do not open everything.
3. **Search before reading.** For each changed item, search its old name, number and status words (pending, next, currently, soon, and the same words in the language of the project) with `git grep -n`. Open only the parts that match, plus the documents that describe the changed area.
4. **Correct** from the source of truth outward: decisions and task documents, then architecture and data, then guides, README and indexes.
5. **Diagrams count.** Correct the source of each affected diagram, then render it again.
6. **Search again** with the same words. Each match left is true, marked as history, or a question for the owner.
7. **Check** links and paths that you touched, and run the commands that you wrote.

| Kind | What it includes |
|---|---|
| Planning | Task documents, backlog, roadmap, designs |
| Decisions and architecture | ADR, architecture, diagrams, dependency maps |
| Product and guides | README, guides, onboarding, examples, changelog |
| Interfaces | API, commands and their help, events, contracts |
| Data | Schema, ER diagrams, migrations, data dictionary |
| Tests | Strategy, plans, manual steps, coverage claims |
| Operation and delivery | Runbooks, deployment, environments, rollback |
| Security and settings | Permissions, privacy, variables, default values |
| Agents and memory | `AGENTS.md`, `CLAUDE.md`, installed skills, saved memories |

## Report

- **Corrected:** each document and what was false.
- **Reviewed and still true:** each document, or the search that shows that nothing affected it.
- **Kinds that the project does not have.**
- **For the owner:** contradictions and gaps, one line each.
- **Status words that you wrote,** to search for them again after the merge.

Say "up to date" only when nothing is left without an answer.
