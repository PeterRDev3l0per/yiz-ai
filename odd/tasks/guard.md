# Guard: checks before every commit, without AI

Objective: `yiz-ai guardia` stops a commit that leaks a key or breaks the project's tests, using a plain program and no tokens. Branch `feature/guard`, single delivery. Tests: `go test ./...` with an isolated HOME.
Panel: Guardia propio de yiz-ai

## Specs

- **S1 No AI.** "ahorrar siempre que se pueda": the same commit always gives the same answer; nothing is sent out and no model is called.
- **S2 Any LLM or harness.** "no depender de tener un LLM concreto": it is a git `pre-commit` hook, so it works for a person and for any agent.
- **S3 Per project.** `yiz-ai guardia on` turns it on in the current repository only. It keeps an existing hook and runs before it. `off` removes only its own lines.
- **S4 The project's knowledge stays in the project.** `.yiz-ai/guardia.json` holds the commands to run. `on` writes it from what it finds (Go, Node, Rust, Python); the owner edits it. Without the file the commands are found again each time.
- **S5 What it checks.** Keys and passwords in the added lines, private files such as `.env`, leftover merge marks, and the project's tests.
- **S6 Self-correction.** "opciones de auto correccion al agente": every problem says where it is, what to do and the command to repeat, in a few lines; the full output stays in a file inside `.git`. A secret is never printed.
- **S7 Fast when it can be.** The same content that already passed is not tested again. Only when the working tree equals what is being committed, because the tests read the working tree.

## Tasks

- [x] G1 (S5, S6) Secrets, private files and merge marks. Inline.
- [x] G2 (S4, S5, S7) Project commands: find, run, remember. Inline.
- [x] G3 (S2, S3) Hook and command, help and docs. Inline.

## Log

- **L1 Request (2026-12-29, owner, verbatim)**: "Si no demorara mucho la construccion del guardian: avanza en paralelo el desarollo de ese guardian mejorado (antes gga) exclusivo de yiz-ai. Me agrada que sugiriras caminos donde se ahorran tokens, o en el mejor caso ni usan, com en el caso del panel, justo esa es la filosifia de yiz-ai, ahorrar siempre que se pueda, sin perder calidad de entrega, razonamiento, determinismo y opciones de auto correccion al agente, no depender de tener un LLM concreto, preferencias se guardan por aparte y conocimiento de cada proyecto para no depender de un LLM o harness externo, si no cambiar el dia que sea y ser agil."
- **L2 Existing hooks**: Mangekyo keeps its own in `.githooks` through `core.hooksPath`, so the guard adds a marked block after the first line instead of replacing the file.
- **L3 Git variables**: git gives its hooks `GIT_DIR` and `GIT_INDEX_FILE`; the project's commands run without them, or tests that use git would touch the real repository.
- **L4 All files count**: a commit with only documents also runs the tests, because tests can read documents (they do in this repository). A check can be limited with `files`.
