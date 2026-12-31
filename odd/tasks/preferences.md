# Owner preferences apart from the core

Objective: yiz-ai connects the rules and skills in the owner's `~/yiz` folder to each program and never writes there. Branch `feature/preferences`, single delivery. Tests: `go test ./...` with an isolated HOME.
Panel: Tus preferencias aparte

## Specs

The approved design is `odd/design/preferencias.md`; the user-facing strings are in Spanish.

- **S1 The owner's folder is his.** "nunca se pierdan al actualizar": install, sync, persona change, restore and uninstall leave `~/yiz` byte-identical. Only `yiz-ai preferencias iniciar` creates it, without overwriting.
- **S2 Rules.** Claude gets one `@~/yiz/reglas/<file>` line per rule in a managed section at the start of `CLAUDE.md`, in alphabetical order. Other programs get the full text in the same section.
- **S3 Skills.** Each `~/yiz/skills/<name>` is linked; `_shared` files are linked one by one. The owner's skill wins over the core's. The core wins in `_shared`.
- **S4 Links are never written through.** Skill installation skips a skill folder that is a link. A real folder is replaced only when it equals the core's copy or the owner's.
- **S5 Missing folder.** Without `~/yiz` and no earlier connection the output is identical to today's. If the folder disappears later, sync keeps the connection and says how to recover it.
- **S6 Command.** `yiz-ai preferencias` lists rules, skills, weight in KB and problems; `yiz-ai preferencias iniciar` creates the folder and its git history.
- **S7 Doctor.** Reports: missing folder, unconnected rule, broken link, repeated name, missing file mentioned by a skill, accidental `@path`, unsaved changes. Each one says how to fix it.
- **S8 Uninstall.** Removes the section and only the links that point into `~/yiz`.
- **S9 No AI, no tokens.** Same input, same result; a second sync changes nothing.

## Tasks

- [x] P1 (S2, S3, S5, S9) Package that plans and applies the connection. Inline.
- [x] P2 (S1, S4, S8) Core protection: skill writer, backup, restore, uninstall. Inline.
- [x] P3 (S2, S3, S5) Install and sync steps, with rollback and messages. Inline.
- [x] P4 (S6, S7) Command, doctor, help and docs. Inline.
- [x] P5 (S1-S9) Rehearsal with the real program in a throwaway home; full suite; independent check of S1/S4/S8 (Risk: item 1, the owner's own files).
- [x] P6 Stage 2: move the owner's rules and skills to `~/yiz`, byte for byte. Inline.
- [x] P8 Tell every assistant where the rules live and how to change them (`guide.md`). Inline.
- [x] P7 Stage 3: clean the SDD and gentle-ai texts by groups, showing each one before and after. Inline.

## Log

- **L1 Request (2026-12-30, owner, verbatim)**: "sí, apruebo el diseño, empieza la etapa 1"
- **L2 Earlier request (verbatim)**: "sí, que yiz-ai las reparta, escribe el diseño completo."
- **L3 Finding (measured)**: with the current program, installing overwrites an owner's skill linked under a core name. Reading `internal/backup/restore.go` adds a second path: a backup taken before the link exists would be restored through it.
- **L4 Kept rule**: `~/.agents/skills` refuses links instead of skipping them (two existing tests pin it), so the skip applies only to each program's own skills folder.
- **L5 Gap found by a test**: Gemini's persona rewrites its whole file, so with `~/yiz` missing the rules would vanish. The step now remembers the section before anything writes.
- **L6 Rehearsal (real program, throwaway home, no network)**: install, sync twice, neutral persona, three restores, sync, uninstall. The owner's folder kept the same checksum at every step; the second sync changed nothing; uninstall returned `CLAUDE.md` to its first text.
- **L7** The design moved to `odd/design/`: a test keeps `docs/` free of retired terms.
- **L8 Independent check, first round: FAIL**. With hand-made links between `~/yiz` and a program, sync could delete the only copy of a skill, and install, restore and uninstall could write or delete there. Separate checks at each writer kept leaving gaps, so one guard (`guard.go`) now finds where the owner's files really are and stops install, sync and uninstall before their first write; restore skips those entries. `preferences_layouts_test.go` runs 14 link layouts, before and after the first install; 12 of them failed before the guard.
- **L9** An alias the owner made by hand is no longer removed as a stale link. The skill list used for backups no longer includes linked skills.
- **L10 Left out, existed before**: text in `CLAUDE.md` that quotes a pair of managed markers inline loses what is between them.
- **L11 Independent check, second round**: the first cases held; it found one more, a link behind a linked folder, and false alarms with links that lead nowhere. The guard now follows links to the end and ignores the ones that lead nowhere. Both are layouts of the test.
- **L12 Accepted**: if the owner links yiz-ai's own state (`~/.yiz-ai/backups` or `panel`) into `~/yiz`, yiz-ai keeps writing its own files there. They are not the owner's files.
- **L13 Final checks**: the reviewer's cases rerun against the last build, all with the owner's files identical. Two sweeps in throwaway homes, 206 program paths moved into `~/yiz` and 191 linked from a skill, each through sync, persona change and uninstall: only yiz-ai's own state (L12) and Go's telemetry changed. Full suite: 57 packages, 0 failures. The menu was not rehearsed; it runs the same steps.
- **L14 Stage 2 (2026-12-30)**. Owner: "listo, ya actualicé, sí te autorizo la mudanza a ~/yiz." 17 rules (28,787 bytes, identical when joined in order), 14 skills and 4 shared texts. Rehearsed first with a copy of the real configuration. The skills seen from Claude are identical to the backup in `~/yiz-ai-mudanza/preferencias-2026-12-30`, and a new session lists the 17 rules and the 14 skills. File names start with a number to keep the original order.
- **L15 Guide (2026-12-30)**. Owner: "es algo que yiz-ai ya sabra como gestionarlas no? es decir ya no le tengo que decir como editarlas, crearlas ,guardarlas, sin importar el LLM o harnesss cierto?" Nothing told the assistant about `~/yiz`; he approved adding it, local commit included. It travels in the section that sync writes, after the rules. In an isolated home, Haiku added, archived and created rules as asked: three local commits, no remote. Not tried with another program.
- **L16 Stage 3, groups 1 and 2 (2026-12-30)**, each approved by the owner: the SDD rules moved to `~/yiz/archivo` or were rewritten for ODD (`2b46b44`, `d281936` in `~/yiz`). 14 rules remain, 23.5 KB.
- **L17 Stage 3, group 4 (2026-12-30)**. Owner: "sí, apruebo, archiva esas dos y adapta las otras cuatro", and after seeing the changes "sí, guárdalos en ~/yiz y mueve el ayudante al archivo". `model-audit` and `project-knowledge-base` are archived with two shared texts that only they used. `sdd-qa-auto-test` is now `qa-auto-test`, instead of archived as the design proposed, and its helper agent is archived. 12 skills remain (`ce5c304` in `~/yiz`). `yiz-ai preferencias` reports everything connected.
- **L18 Documents (2026-12-30)**. Owner: "eso siempre se tiene que hacer, es parte de mantener al día cada proyecto que es tocado o modificado por LLMs". Rule 04 is now non-negotiable and has no short version (`6b9c93b` in `~/yiz`).
- **L19 Stage 3, group 3 (2026-12-30)**. Owner: "sí, apruebo la limpieza de las 7 reglas, aplícala". Rules 06 and 12 to 17 no longer mention gentle-ai, SDD phases or the old persona (`3cee263` in `~/yiz`); verbatim quotes and past cases stay. `yiz-ai preferencias` reports everything connected. The feature is closed.
