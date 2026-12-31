# Antigravity in the installer

Objective: yiz-ai configures Google Antigravity as it does Claude Code. Branch `feature/antigravity`, on top of `fix/review-remote-approval` (`7aecca096`). Delivery strategy: single delivery to `main` with the owner's OK. Tests: `./scripts/test.sh`.
Panel: Antigravity

## Specs

- **S1 Goal.** "habilitar la instalacion o hacerla compatible con gemini/antigrativy", then "si vamos por la de sub que serpia antigravity": Antigravity, which the owner's subscription covers, not Gemini CLI.
- **S2 Same result.** The installer offers it, `sync`, `doctor` and `uninstall` know it, and it gets the instructions, `~/yiz`, the skills, the memory, Context7 and CodeGraph.
- **S3 Security.** The review before installing an extension works in Antigravity too, without AI. A secret and `--no-verify` stay blocked where Antigravity allows it.
- **S4 His files stay.** What he has in `~/.gemini` (172 permissions, the CodeGraph server, his own rules) is never lost, and uninstalling leaves it as it was.
- **S5 Learn from others.** "podrias ayudarte a facilitar la busqueda de cómo lo integran otros harness como el de gentle-ai".
- **S6 Claude Code does not change.**

## Tasks

- [x] T1 (S1, S2) Adapter, catalog, installer and commands.
- [x] T2 (S2, S4) Instructions as global rules, within the limits of Antigravity.
- [x] T3 (S2, S4) Memory, Context7 and CodeGraph in the shared MCP file.
- [x] T4 (S3) Review hook with the rules of Claude Code, for the app and the CLI. Commit `bf0c0aced`.
- [x] T5 (S2) Judgment Day agents.
- [x] T6 (S2, S6) Documents, trial in an isolated home and independent verification.

## Log

- **L1 Requests (2026-12-30, owner, verbatim)**: "sí, aplica esas decisiones y arranca con Antigravity" / "en paralelo y si no hay problema, ve avanzando o comenzando con lo de antigravity." / "Para lod el tema de hacerlo compatible con antigravity; podrias ayudarte a facilitar la busqueda de cómo lo integran otros harness como el de gentle-ai."
- **L2 Facts of the documentation (read 2026-12-30)**: the app and the CLI (`agy`) share `~/.gemini/config`: `rules/*.md` with a mandatory `trigger`, `skills/`, `agents/`, `mcp_config.json` and `hooks.json`. A rule file over 24,000 bytes is cut; all the active ones share 20,000 tokens. A `PreToolUse` hook on `run_command` reads `toolCall.args.CommandLine` and answers `{"decision":"ask","reason":"…"}`; a hook that fails lets the command run. Permissions live in `~/.gemini/antigravity-cli/settings.json` for the CLI; the app keeps its own, set from its screen. Sources: antigravity.google/docs/rules-workflows, /hooks, /permissions, /subagents, /mcp, /skills.
- **L3 How others do it**: gentle-ai (`571dce470`, today) keeps the adapter and the rule publisher that yiz-ai removed in `344978492`, byte for byte. It cuts the instructions at headings, 24,000 bytes per file and 54,000 bytes always active, a number that it measured with `agy` 1.4.12; the rest loads on demand. It registers its memory with a plugin, a lock and a rollback of its own, and leaves permissions to the user. Superpowers installs as a plugin with only its skills and a table of tool names.
- **L4 Decisions**: take the rule publisher; put the memory in the shared MCP file, as the documentation says, without a plugin; use one `hooks.json` for the app and the CLI, which gentle-ai does not do.
- **L5 What changed on the way**: the documentation of the hooks also covers files, so one hook enforces the rules of Claude Code in the app and the CLI, and yiz-ai writes nothing in the settings of the CLI (T4). It answers `force_ask`, because `ask` skips what the owner allowed for good and he has 172 of those. The command itself answers a question when yiz-ai is missing or fails, since Antigravity lets a command pass after a failed hook.
- **L6 Measured**: with the owner's 14 rules the instructions add up to 102,715 bytes. The always loaded part is 53 KB and holds the security rules, all of his, the persona, the method and most of the memory protocol; the rest of it and CodeGraph load on demand. In an isolated home, install, sync and uninstall left the files that were there identical (sha256). `doctor` ran the desktop app to ask for its version, and no longer does.
- **L7 Not measured**: nothing ran inside Antigravity itself. `agy` is not installed here and the app belongs to the owner's session, so he does the first real test.
- **L8 Independent verification, round 1**: S1, S2, S5 and S6 held; removing either assistant left the files of the other identical. Fixed with tests: secrets read or changed by the usual file commands and redirections, new files behind a link, and a project scope that Antigravity does not read. Corrected in the documents: what stays loaded. The official page says that `{}` "doesn't approve the tool call without prompting".
- **L9 Known limits**: a skill with the name of one of yiz-ai is replaced, with a backup, as in Claude Code (now in the backlog; the owner has none there). Comments in `hooks.json` and `mcp_config.json` are lost when yiz-ai writes them. In Claude Code, copying into `~/.gemini/config/agents` or `plugins` now asks: they are extensions too.
- **L10 Round 2**: the project scope, the links and the documents held, and the review hook of Claude Code answered the same as before for 82 commands. The options of `grep`, `rg`, `sed`, `awk` and `cd` are now read by one table instead of by case, so a pattern such as `.env` is not taken for a file, nor a file for a pattern; each reported case has its test. A program that opens files by itself is still out of reach, as in Claude Code.
- **L11 First real trial (2026-12-30, Antigravity 2.19.1, the owner)**: it read a `.env` and refused `yiz-ai --help`. Two causes. Its tools are `view_file` and `write_to_file`, while the official page names `read_file` and `write_file` and calls the others retired; the program of 2.43.1 still mentions both, "view_file on legacy runners", so the hook now watches both. And 2.19.1 takes an answer without a decision as a refusal, while 2.43.1 documents "optional, defaults to allow". A call of the newer one carries an `id`; without it, the answer always has a decision: `allow` for a file of the project and `ask` for the rest, because its guide says that `allow` runs without asking. The folder comes from `Cwd` or `workspacePaths`: there is no `cwd`. Copying or moving a protected file is now blocked too, also in PowerShell and `cmd`.
- **L12 Before the second trial**: the contract of 2.43.1 was read from the package, without installing it.
- **L13 Second real trial (2026-12-30, Antigravity 2.43.1 on Linux, the owner)**: `yiz-ai --help` ran; reading `.env` with `read_file` and `cp .env copia.txt` were refused with the reason of yiz-ai.
- **L14 Memories of another project (2026-12-30, the owner)**: "No se pudo guardar en yiz-brain para este proyecto". Antigravity starts one memory server for every project: in the folder of the app on Windows, and on Linux in the folder it was opened from, so a save without a project went silently to that one. A save now takes the folder of the call (`directory`), and Antigravity's server runs with `--workspace=required`: a call that names neither folder nor project is refused with the way to correct it. The panel was empty for the same reason: it already shows a project that only the memory knows.
