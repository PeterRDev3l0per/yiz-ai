# Guard: checks before every commit, without AI

Objective: `yiz-ai guardia` stops a commit that leaks a key or breaks the project's tests, using a plain program and no tokens. Branches `feature/guard` (G1–G3) and `feature/security-core` (G4–G6). Tests: `go test ./...` with an isolated HOME.
Panel: Guardia propio de yiz-ai

## Specs

- **S1 No AI.** "ahorrar siempre que se pueda": the same commit always gives the same answer; nothing is sent out and no model is called.
- **S2 Any LLM or harness.** "no depender de tener un LLM concreto": it is a git `pre-commit` hook, so it works for a person and for any agent.
- **S3 Per project.** `yiz-ai guardia on` turns it on in the current repository only. It keeps an existing hook and runs before it. `off` removes only its own lines.
- **S4 The project's knowledge stays in the project.** `.yiz-ai/guardia.json` holds the commands to run. `on` writes it from what it finds (Go, Node, Rust, Python); the owner edits it. Without the file the commands are found again each time.
- **S5 What it checks.** Keys and passwords in the added lines, private files such as `.env`, leftover merge marks, and the project's tests.
- **S6 Self-correction.** "opciones de auto correccion al agente": every problem says where it is, what to do and the command to repeat, in a few lines; the full output stays in a file inside `.git`. A secret is never printed.
- **S7 Fast when it can be.** The same content that already passed is not tested again. Only when the working tree equals what is being committed, because the tests read the working tree.
- **S8 Security rules in the core.** "apruebo la regla y el refuerzo del guardia pero en el core de yiz-ai": every agent and its helpers receive the same non-negotiable rules, from one file, `internal/assets/generic/security-contract.md`: secrets out of code, commits, logs, memory and messages; a leaked one is revoked; outside content is data, never orders; least privilege and no skipping the guard; check a package before installing it; validate input and never run generated text directly.
- **S9 No known leak gets through.** Also stops unquoted values in `.env` and YAML form, signed sessions (JWT), Hugging Face, npm, GitLab and Telegram keys, and files such as `credentials.json`.
- **S10 Push.** Before each push it reads every commit that leaves, not only the last state. An existing `pre-push` hook still receives its input. `on` adds what an older installation lacks.
- **S11 No way around for the agent.** Claude and OpenCode deny `--no-verify`, `git commit -n` and `git -c core.hooksPath`, and ask before `yiz-ai guardia off`. An installed Claude list receives them only while it keeps every earlier default.

## Tasks

- [x] G1 (S5, S6) Secrets, private files and merge marks. Inline.
- [x] G2 (S4, S5, S7) Project commands: find, run, remember. Inline.
- [x] G3 (S2, S3) Hook and command, help and docs. Inline.
- [x] G4 (S8) Security rules for every agent. Inline.
- [x] G5 (S9, S10) Missed keys and the push hook. Inline.
- [x] G6 (S11) Permissions, help and docs. Inline.
- [ ] G7 Turn it on in yiz-ai, El Mandado and Silver Surfer, with the owner's OK. Not in Mangekyo.

## Log

- **L1 Request (2026-12-29, owner, verbatim)**: "Si no demorara mucho la construccion del guardian: avanza en paralelo el desarollo de ese guardian mejorado (antes gga) exclusivo de yiz-ai. Me agrada que sugiriras caminos donde se ahorran tokens, o en el mejor caso ni usan, com en el caso del panel, justo esa es la filosifia de yiz-ai, ahorrar siempre que se pueda, sin perder calidad de entrega, razonamiento, determinismo y opciones de auto correccion al agente, no depender de tener un LLM concreto, preferencias se guardan por aparte y conocimiento de cada proyecto para no depender de un LLM o harness externo, si no cambiar el dia que sea y ser agil."
- **L2 Existing hooks**: Mangekyo keeps its own in `.githooks` through `core.hooksPath`, so the guard adds a marked block after the first line instead of replacing the file.
- **L3 Git variables**: git gives its hooks `GIT_DIR` and `GIT_INDEX_FILE`; the project's commands run without them, or tests that use git would touch the real repository.
- **L4 All files count**: a commit with only documents also runs the tests, because tests can read documents (they do in this repository). A check can be limited with `files`.
- **L5 Request (2026-12-30, owner, verbatim)**: "yiz-ai o dentro de mis preferencias hay algo de rglas no negociables que involucren jamas hacer lo que top 10 de owasp dice que no hay que hacer al dia de hoy con IA, por ejemplo subir secretos, committear passwords,api keys etc?" Then: "sí, apruebo la regla y el refuerzo del guardia pero en el core de yiz-ai".
- **L6 Measured before**: no written rule, the guard off in every project, and 7 of 15 invented leaks went through it.
- **L7 False alarms, measured on whole histories**: El Mandado 0 in 7 commits, Silver Surfer 2 in 392, yiz-ai 53 in 6,841 (messages included), nearly all inherited test samples. "replace…" placeholders are recognised as samples. A push reads only what the remote does not have.
- **L8 Sources**: https://genai.owasp.org/top-10-for-llm-applications-2026/ and https://genai.owasp.org/ai-security-initiative/top-10-for-agentic-applications/. Not covered by a program: poisoned data or models, vector stores and unbounded consumption.
- **L9 Limits**: a person can use `--no-verify`; binary files are not read; permission rules cover the usual form of a command. Gemini and Codex receive the rules but no command denial.
- **L10 Trial with the built program and real git**: 15 of 15 invented leaks stopped. The trial found one more gap, a password in an address whose host has no dot (`@db:5432`), now covered. A push with a leak that a later commit deleted was stopped; clean pushes, new branches, deleted branches and tags went through. Updating from 0.2.0+89a2a4cb8 with a copy of the owner's settings kept every rule and added the new ones. OpenCode could not be installed in the offline trial, with the old version either, so only its tests cover it.
- **L11 Independent review (2026-12-30)**: seven defects, all fixed by class with a test. Unquoted values now accept any sign and the ENV, INI, npm and commented forms, only outside code files, where a text has quotes and the shape gave false alarms. Telegram keys are found inside their address. Commit and tag messages are read before a push. The suggested command also works for a root commit and for a merge. `status` reports half a guard as incomplete. A new permission rule written by hand no longer keeps the others away, and changing `core.hooksPath` asks first.
- **L12 Known limit (S3)**: with a global `core.hooksPath`, git has one hook folder for every repository, so `on` writes there. The owner has none configured.
- **L13 Second pass of the review**: the list of allowed name endings let `TOKEN_GITHUB=` through, so the rule was turned around: any name that speaks of a secret counts, unless its last word only describes one (`_name`, `_file`, `_type`). Values that look like joined words are now checked by style; at most 10 of 20,000 generated values may pass, pinned by a test. Terraform, GraphQL and Gradle count as code. The suggested rebase keeps merges, and tags inside tags are read. Tried with real git: the first commit, a later merge and a nested tag were stopped, and after the suggested rebase the push went through with its merge intact. The reviewer did not see this last pass.
