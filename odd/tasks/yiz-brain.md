# yiz-brain: yiz-ai's own memory engine

Objective: turn the Engram v3.9.0 copy in `brain/` into yiz-brain, local only, under its own name. Branch `feature/yiz-brain`, single delivery, no pull requests. Tests: `gt.sh` with an isolated HOME, run from `brain/`.
Panel: yiz-brain, tu memoria local

## Specs

- **S1 Own engine.** "yiz-ai tendra su propio engram y este debe llamarse yiz-brain". The command, the MCP server, the data folder, the per-project folder, the environment variables, the plugins and every visible text say yiz-brain. The MCP tools keep their `mem_*` names (assumption: skills and instructions depend on them).
- **S2 Local only.** "local memory only", "no Engram Cloud": no cloud command, server, client, dashboard, autosync, dependency or guidance remains. The local export and import of memories to a project folder stays.
- **S3 Nothing unused.** Nothing of Pi, no telemetry, no self-update or release announcement, no upstream release and signing machinery.
- **S4 His memories come along.** `yiz-brain import-engram` brings a copy of the memories in `~/.engram`. The original is opened read-only and stays byte for byte as it was. Running it twice does not duplicate anything. It reports how many sessions, memories and prompts came over, and fails without leaving a half-made database.
- **S5 Living next to Engram.** Both can be installed and running at once: different data folder, port, socket, process and MCP names.
- **S6 Credits.** MIT licence and authorship of Engram stay. Engram is a trademark, so the name is only used to give credit and to name the source of the import.
- **S7 Language.** Messages a person reads in the terminal interface are in professional Spanish; tool descriptions and instructions that Claude reads stay in English.

## Tasks

- [x] B1 (S2, S3) Remove cloud, Pi, telemetry, updates and the upstream release machinery. Delegated.
- [x] B2 (S1, S5, S6) Rename to yiz-brain. Delegated.
- [x] B3 (S4) `yiz-brain import-engram`. Delegated.
- [x] B4 (S7) Terminal interface in Spanish with the Acero colours. Inline.
- [x] B5 (S1) Connect yiz-ai to yiz-brain instead of Engram. Delegated. Commit `02956471e`.

## Log

- **L1 Request (2026-12-29)**: "por cierto estas teniendo en consideracion que yiz-ai tendra su propio engram y este debe llamarse yiz-brain?"
- **L2 Approval (2026-12-29)**: "todo lo que puedas adelentar en paralelo hazlo para avanzar y liberar la primer versión de yiz-ai lo mas pronto posible, asi como ya instalarla y probarla y borrar todo lo de gentle-ai de mi pc. SI hagamos lo que propones, si podemos adelantar en paralelo mucho mejor."
- **L3 Base**: Engram v3.9.0 (`fa4ed0b3`, 2026-12-22, MIT) imported with `git subtree add --prefix=brain`. It is a separate Go module, so the root module does not build it. One repository means one install script for both programs (parent's choice).
- **Evidence (2026-12-29)**: B1 `57754770c`, B2 `973d4b757`, B3 `7500e89a5`. The parent imported a copy of the owner's memories: 789 of 789 identical in all 22 columns, 12 sessions, 93 relations, integrity ok, second run adds nothing. `brain/.yiz-brain/config.json` is needed by 13 tests of `internal/mcp`; upstream kept it at the repository root.
- **Known**: `mem_save` with an explicit project that has no memories yet is refused and points to automatic detection (upstream behaviour).
