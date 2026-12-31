# yiz-ai clean base (stage 1)

Objective: turn a full copy of gentle-ai v5.4.0 into yiz-ai's clean base. Branch `feature/clean-base`, base commit `b0b83bf3f` (tag `v5.4.0`).
Delivery: work-unit commits pushed to the private `origin`; `main` moves only by ff-only merge after green tests and the owner's final OK. No PRs, tags or releases.
Panel: Base limpia de yiz-ai
Test runner: `go test ./...` with an isolated HOME and a system-only PATH. The owner's machine and its installed gentle-ai are never touched.

## Specs

- **S1 Base.** "remodelamos": keep the full gentle-ai copy and history, remove what is not used. Keep the MIT license and authorship (owner decision from an earlier round).
- **S2 Remote.** "de una vez crea el repo remoto tambien para que ahi vayas subiendo los cambios". Private repository.
- **S3 Removed parts.** yiz-ai carries no RDD, no Engram Cloud (local memory only), nothing of Pi and nothing of gentle-shell. "quita también la telemetría".
- **S4 Agents.** "solo Claude Code unicamente en esta primer version, despues solo será opencode, gemini, codex." Claude Code is active; OpenCode, Gemini and Codex stay in the code but dormant; every other adapter is removed.
- **S5 Own identity.** Command `yiz-ai`, state folder `~/.yiz-ai`, block markers `yiz-ai:*`. The updater must never download gentle-ai over yiz-ai.
- **S6 Installer.** "asi como el installer hecho con de bubble-tea o go creo": same Go + Bubble Tea installer, brush logo, Acero palette, only the menus in use, copy in Spanish. The owner sees real screenshots before it counts as done.
- **S7 Documentation.** "ajustemos la documentacion ya con el branding de yiz-ai": delete docs about removed parts, rewrite README and guides in professional Spanish, state "basado en Gentle AI" as TRADEMARKS.md allows. Instructions that Claude reads stay in English.
- **S8 Preferences layer (stage 2, recorded here so stage 1 does not block it).** "yiz-ai tendra su apartado de preferencias muy alla de lo que el core de yiz-ai tengo no? como por decir gentle-ai en su core tienen reglas, odd, tdd etc, que son diff a preferencias de como me gustaría que yiz-ai me hable me exploque, etc, es decir, debe soportar ese tipo de customs." Core (rules, ODD, TDD) and preferences (how it talks and explains, tastes) are separate layers; an update never touches preferences.
- **S9 Safety.** yiz-ai is not installed on the owner's machine until stage 2 protects his rules and skills.

## Tasks

- [x] T1 (S1) Local copy with full history, `main` at v5.4.0, push to upstream blocked. Inline.
- [x] T2 (S2) Private GitHub repository, Actions disabled before the first push. Inline.
- [x] T3 (S1) Baseline of the untouched test suite. Inline. See L10.
- [x] T4 (S3) Remove gentle-shell. Inline. Commit `c43f07078`.
- [x] T5 (S3) Remove telemetry. Inline. Commit: see `refactor!: remove telemetry`.
- [x] T6 (S3, S4) Remove Pi and the adapters that are not Claude Code, OpenCode, Gemini or Codex. Delegated to one worker (context backstop), verified by the parent. Commit `344978492`.
- [x] T7 (S3) Remove RDD; rescue the locking that `filecoord` and `statecoord` use. Lock inline (`6f72e9dc9`); the rest delegated to one worker (context backstop), verified by the parent. Commit: `refactor!: remove receipt-driven development`.
- [x] T8 (S1) Remove upstream GitHub workflows, release signing and leftovers. Inline. Commit `54376c446`.
- [x] T9 (S5) Rename command, state folder and markers; disconnect the updater. Delegated. Commits `978bc56d7`, `8b90255b0`.
- [x] T10 (S6) Rebrand the installer and show screenshots. Inline. Commits `be34dcfe5`, `890fe1651`.
- [x] T11 (S7) Documentation. Inline. Commit `ebb92d2f1`.

## Log

- **L1 (2026-12-29, owner, verbatim)**: "remodelamos, y quita también la telemetría, y ajustemos la documentacion ya con el branding de yiz-ai asi como el installer hecho con de bubble-tea o go creo."
- **L2 (2026-12-29, owner, verbatim)**: "sí, apruebo el plan, empieza con la copia. SOlo que yiz-ai tendra su apartado de preferencias muy alla de lo que el core de yiz-ai tengo no? como por decir gentle-ai en su core tienen reglas, odd, tdd etc, que son diff a preferencias de como me gustaría que yiz-ai me hable me exploque, etc, es decir, debe soportar ese tipo de customs. y de una vez crea el repo remoto tambien para que ahi vayas subiendo los cambios."
- **L3 Evidence, T1**: `git rev-list --count HEAD` = 5316; `git describe --tags` = v5.4.0; `upstream` push URL is `no-push`.
- **L4 Evidence, T2**: repository private, Actions permissions `enabled=false`, remote `main` = local `main` = `b0b83bf3f423`, 0 workflow runs, no tags pushed.
- **L5 Decision**: gentle-shell goes before telemetry because it embeds telemetry stages; removing it first avoids editing code that is about to disappear.
- **L6 Sizes measured on v5.4.0 (non-test Go lines)**: total 183,820; `internal/reviewtransaction` 36,414; `internal/cli/review*` 22,743; `internal/shellinstaller` 22,890.
- **L7 Evidence, T4**: `cmd`, `internal/tui`, `internal/app` green; 670 files and 97,247 lines removed (`git diff --cached --shortstat`).
- **L8 Evidence, T5**: `internal/app`, `agenthooks`, `uninstall`, `tui`, `assets` and the install/sync subset of `internal/cli` green. `TestCheckOpenCodeProfileReportsPersistence` and `TestSyncRollbackRestoresRetiredSDDAssets` also fail on the untouched v5.4.0 on this machine, so they are environmental.
- **L9 Kept on purpose**: `internal/components/uninstall` still recognizes the old `gentle-ai telemetry runtime ...` hook commands so an uninstall can clean a machine that had gentle-ai. Stage 2 migration must also remove them when yiz-ai replaces gentle-ai.
- **L10 Baseline (v5.4.0 untouched, isolated HOME, this machine)**: fails outside gentle-shell are `TestCheckOpenCodeProfileReportsPersistence`, `TestSyncRollbackRestoresRetiredSDDAssets`, `TestPartialReleaseIdentityNeverDowngrades`, `TestCIBuildStillProducesReleaseProvenance`, `TestOwnershipReuseRejectsLedgerWithoutMutation/hash_number`, `TestWindowsFullSuiteShardsCoverEveryTestName`, `TestCIUnitTestsCLIShardsCoverEveryTestName`. `internal/cli` took 297 s.
- **L11 Evidence, T7**: the parent reran the whole suite (76 s): only baseline failures remain, plus `TestRunDoctorToolExecution/hanging_launcher_child`, which passes alone three times (time limit under load). `go vet ./...` clean on linux, windows and darwin.
- **L12 Instructions kept**: for Claude Code the ODD-only text is byte-identical to what upstream renders without RDD, except that ", not RDD" is gone. Codex regains a delegation table its old strip step dropped by accident.
- **L13 For the stage 2 migration**: skills `rdd-defect-workflow`, `gentle-ai-bench` and the `_shared` review files are no longer installed, but copies left by gentle-ai are not removed; the five `review-*` agents are removed only when the ownership ledger proves they are ours.
- **L14 Upstream links to cut in T9**: the TUI also downloads a notice from `Gentleman-Programming/gentle-ai/releases/download/advisory/advisory.json`.
- **L15 Evidence, T6**: the parent reran the full suite: 60 packages ok; the only failures are `TestCheckOpenCodeProfileReportsPersistence`, `TestOwnershipReuseRejectsLedgerWithoutMutation/hash_number`, `TestPartialReleaseIdentityNeverDowngrades` and `TestCIBuildStillProducesReleaseProvenance`, all in the L10 baseline. The worker compared 521 installed files before and after; only `state.json` digests and timestamps differ (reported by the worker, not re-measured).
- **L16 Migration finding (measured, isolated HOME)**: the gentle-ai 5.4.0 uninstaller leaves about 500 lines in `CLAUDE.md` and 8 agents, and `uninstall --all` fails. Stage 2 needs its own one-time clean-up of gentle-ai 5.4.0. The digest tables that recognize files of older versions are therefore not needed and go away in T9.
- **L17 Owner decision (2026-12-29, "si me agrada esa idea"), for the panel stage**: one local panel process that starts after install and at login, and that every session silently checks and revives; done cards stay visible 24 hours and then move to a searchable history per project; Done needs evidence; dead sessions move their card to "Te toca a ti"; backlog clean-up is only suggested; nothing is deleted; no tokens.
- **L18 Next step**: T8, then T9. Helpers and drafts are in `odd/prep/clean-base/` (delete that folder when stage 1 closes): `rename.py` turns gentle-ai into yiz-ai and already compiled in a rehearsal; the failures left were the old-version digests, the updater and its tests. `logo.go.txt` and `styles.go.txt` are the installer look for T10, `tuishot.*` take real pictures of the installer, `README.draft.md` and `install.sh` are drafts for T11 and T9, `gt.sh` runs tests with an isolated HOME.
- **L19 Owner decision (2026-12-29, "sí, dejemos ese punto medio como el modo normal")**: Claude works freely on normal work and asks before delicate actions; secrets and total deletions are blocked.
- **L20 Owner request (2026-12-29)**: see in every session "Yiz-ai: ready", the model, the context used and the subscription limits; choose the compaction point in the installer; at least two own Claude Code themes. Done in `890fe1651`. He chose 400k for himself. Simulation over his 3 long sessions, cost only: 200k +14 %, 600k +19 %, 700k +29 % against 400k; quality was not measured.
- **L21 Release branch**: `release/0.1.0` starts at `feature/yiz-brain` and carries the work of `feature/clean-base` on top, cherry-picked because no merge commits are used. The version lives in `VERSION`.
- **L22 Evidence**: on the release branch 57 packages of yiz-ai pass. Rehearsal on a copy of the owner's configuration with Claude Code 2.1.358: move, install, import and `claude mcp list` (yiz-brain connected) all worked.
- **L23 Not run**: the Docker end-to-end suite and the dead-code ratchet.
- **L24 Next**: panel, Mexican persona, ODD/SDD suggester, preferences layer, remaining English messages.
- **L25 Owner, 2026-12-30, changes S4**: "No solo lod el hacerl ocompatible con opencode y los demas queda fuera del backlog, eso no lo haremos, solo será para claude y antigravity". yiz-ai is offered only for Claude Code and Antigravity. The dormant code of OpenCode, Gemini and Codex stays until the owner decides otherwise.
