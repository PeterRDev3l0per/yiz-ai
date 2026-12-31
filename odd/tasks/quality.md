# Automatic checks and safe releases

Objective: every push is checked on Linux and Windows, and a version is published only after the same checks. Branch `feature/windows`. Delivery strategy: together with Windows, to `main` with the owner's OK. Tests: `scripts/ci.sh`.
Panel: Revisión automática

## Specs

- **S1 Checks.** "configura el repositorio, en este caso para que tenga automatizados pipeline de CI/CD para revisión de código y ese tipo de cosas".
- **S2 Goal.** "automatizar lo mas que se pueda el desarollo de yiz-ai y tenerlo sin vulnerabilidades, pipeline de buenas practicas, y hasta deployment seguro".
- **S3 Release.** "Para que promuevas con etiqueta la nueva versión para release."
- **S4 Limits.** No AI, no tokens and no actions that `yiz-ai revisar` refuses. The same checks run on any computer. Only the owner publishes.

## Tasks

- [x] T1 (S1, S4) `scripts/ci.sh` and the workflow `calidad.yml`.
- [x] T2 (S2) Settings of the repository: CodeQL, Dependabot alerts, secret scanning with push protection, read-only Actions, and `main` without deletion or rewriting.
- [x] T3 (S1) Green on Linux and on a real Windows.
- [x] T4 (S2) `main` requires "Calidad aprobada".
- [x] T5 (S3) Version 0.3.0: tag `v0.3.0` (`1aa392edc`), and the draft that `publicar.yml` prepares (run 52888377811, second attempt).

## Log

- **L1 Request (2026-12-30, owner, verbatim)**: "Sí, te autorizo que lo subas a la rama y de hecho configura el repositorio, en este caso para que tenga automatizados pipeline de CI/CD para revisión de código y ese tipo de cosas, para aprovechar que todo nuestro código liberado hacia GIS AI sea de la mejor calidad." Later: "Si la idea es automatizar lo mas que se pueda el desarollo de yiz-ai y tenerlo sin vulnerabilidades, pipeline de buenas practicas, y hasta deployment seguro", and "Ok de acuerdo, en un rato mas pruebo antigravity Aqui y en una pc con windows. Por otro lado, ya no tenemos nada mas restante? Si no. Para que promuevas con etiqueta la nueva versión para release."
- **L2 No actions of others**: `yiz-ai revisar` answered "NO PASA" to `actions/checkout`, for a dependency with a known flaw. The code comes with plain git.
- **L3 First run (52849645161)**: Linux passed its tests and the installation; the format check failed, because each version of Go formats one expression differently, and it is now written so that both agree. Windows installed, reviewed commands and used the memory. Errors of the program found there and corrected: with `~/yiz/skills` linked to `~/.agents/skills`, installing wrote over the owner's skills, because Windows writes that folder through its own transaction and its paths never reached the owner's guard; uninstalling did not wait for the panel to release its log; and the memory map did not open its database. The rest were tests that assumed Linux paths, or the short name of the temporary folder.
- **L4 Known flaw**: Dependabot reported `golang.org/x/text`; updated to 0.41.0, the version that yiz-brain already used.
- **L5 CodeQL, 23 alerts read one by one**: none is a flaw that can be used here. Links of a diagram only accept an `.html` file of the same folder; the expression that can be slow reads diagrams drawn on the same computer, and drawing stops after two minutes; the cookie without `Secure` belongs to a panel that only answers on 127.0.0.1; the paths of yiz-brain come from a service that only listens on 127.0.0.1, where asking for a key is optional; and the rest are sizes and an expression that searches, not one that validates. They stay open until the owner decides.
- **L6 Left out on purpose**: the tests of the Codex adapters do not run on Windows, because yiz-ai does not offer Codex yet.
- **L7 Second run (52870122471)**: everything passed except five tests of yiz-brain on Windows, all of them of their surroundings: Git Bash gives its programs the right to open locked files, so the tests that lock one run in PowerShell; the project and the temporary folder are on different drives; one expected the home of another case; and one belongs to Codex.
- **L8 Third run (52873332432, `8638ddaee`, 2026-12-30)**: every job passed, Windows included. `main` now requires "Calidad aprobada" from GitHub Actions (ruleset 30931654), so a commit reaches it only after passing on its branch.
- **L9 The owner's trials (2026-12-30)**: Antigravity on Linux and on Windows. What they found is in `antigravity.md` and `windows.md`, corrected on this branch; run 52881892706 (`8c740aebc`) passed every job.
- **L10 Documents reviewed for 0.3.0**: README, the guides in `docs/`, the README of yiz-brain, AGENTS.md, the backlog and the sheets with open tasks. Corrected: README, `uso.md`, the README of yiz-brain, the backlog, `guard.md` (G7 was done) and `windows.md`. The repository has no database, API or server documents of its own.
- **L11 Clocks too tight (2026-12-30)**: with the same commit `1aa392edc` that had passed every job, two tests failed on a busy Windows: one refused a source in 5.1 s and allowed 5 (run 52888377811), and one write of yiz-brain took more than 15 s (run 52888374001). Both now allow more time; what they check has not changed. The failed job of the release was repeated on the same tag and passed. The three packages match `SHA256SUMS`, and those of Linux answer 0.3.0.
