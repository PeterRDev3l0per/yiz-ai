# yiz-ai on Windows

Objective: install and use yiz-ai, with Claude Code and Antigravity, on native Windows. Branch `feature/windows`. Delivery strategy: single delivery to `main` with the owner's OK. Tests: `./scripts/test.sh`, and the ones compiled for Windows.
Panel: Windows

## Specs

- **S1 Goal.** "ahora se que es para linux, pero podemos hacerlo compatible con windows; para avanzar en eso gentle-ai ya lo tenia, de ahi puedes tomar la referencia".
- **S2 Install.** A person with Git for Windows and Go installs and updates from the clone, and every message names something that works there.
- **S3 Security.** What is reviewed, asked and blocked on Linux is too on Windows, whatever shell the assistant uses.
- **S4 The owner's files.** Installing never writes through a link into `~/yiz`, also when Windows does not allow symbolic links.
- **S5 Linux does not change.**

## Tasks

- [x] T1 (S2) Installer, tests script, messages and documents.
- [x] T2 (S3) PowerShell in the review of Claude Code, and Windows commands and paths in the one of Antigravity.
- [x] T3 (S4) Links without administrator rights.
- [x] T4 (S2) The guard finds the shell of Git and Python.
- [x] T5 (S1) Trial on a real Windows, with Antigravity.

## Log

- **L1 Request (2026-12-30, owner, verbatim)**: "duda esto que estamos construyendo de yiz-ai para claude code y antigravity es compatible con windows? ahora se que es para linux, pero podemos hacerlo compatible con windows; para avanzar en eso gentle-ai ya lo tenia, de ahi puedes tomar la referencia. (trabajalo en paralelo si es que no esta para windows)."
- **L2 Starting point, measured**: both modules build, pass `go vet` and compile their tests for Windows. Under `wine`, 50 of the 61 packages of yiz-ai pass; most failures of the other 11 are programs that are missing there (`git`, `go`, `npm`, PowerShell). The database of yiz-brain does not open there: its check of the identity of a file fails. That code comes unchanged from Engram 3.9.0, so it may be `wine`; only a real Windows tells.
- **L3 Facts of the documentation (code.claude.com, tools-reference and hooks)**: with Git for Windows, a rule that denies a Bash command also turns off the PowerShell tool, so the rules of yiz-ai already send everything through Bash. Without those rules, or without Git Bash, PowerShell is on, and a hook has to match `Bash|PowerShell`.
- **L4 Decisions**: Git is already required and brings Git Bash, so `scripts/install.sh` serves Windows too instead of a second installer in PowerShell, which is what gentle-ai has. Without the right to create symbolic links, a folder is linked with a junction, which needs none.
- **L5 Cause of L2 (2026-12-30)**: the check asked for the `-shm` file of SQLite without sharing it, and `wine` refuses that while SQLite keeps it mapped. Asking for it in shared mode, one line in `generation_stat_windows.go`, opens the database there. What still fails in `wine` needs `git`, `go` or real symbolic links, or passes the limit of 50 s that the trial gives each package.
- **L6 Found on the way, both fixed**: `yiz-ai sync` repaired the hook of the review without saying it, on any system; and uninstalling on Windows left the hook that refreshes the skills, because only its Linux form was recognised.
- **L7 First independent verification**: S3 and S4 failed. PowerShell was rewritten with regular expressions, which missed assignments, lists, blocks, pipelines and other forms; and the protection of `~/yiz` did not see through junctions, because Go does not follow them. The rewrite became a reader by structure (`internal/intake/command/windows.go`), apart from the one of Linux, with every reported case as a test; and `dirlink.Resolve` asks Windows for the real path, also in the review of extensions.
- **L8 Second independent verification**: S4 and S5 hold, and 1.24 million random lines did not break the reader. Seven more forms of PowerShell were corrected, with their tests: three refused by mistake and four that opened a protected file. There was no third round; the tests cover each case.
- **L9 Known limits**: the same as on Linux, a program that opens files by itself and writing a command so that it cannot be read. Antigravity does not say which shell it uses on Windows, so its lines are read as PowerShell and as `cmd`, and the stricter answer wins.
- **L10 Pending when this was written**: T5. `wine` has no Git Bash, PowerShell, Claude Code or Antigravity, so the installer script ran on Linux with those programs simulated.
- **L11 Real Windows (2026-12-30)**: GitHub runs every push there. Installing, reviewing commands, the memory and uninstalling pass; what it found is in `quality.md`. T5 still needs Claude Code and Antigravity on a computer with Windows.
- **L12 Real trial with Antigravity on Windows (2026-12-30, the owner)**: the program works there. Two faults of the panel, both reproduced by `TestPanelStaysWithoutWindows` with the old code: it had no console, so Windows opened a visible one for each `git` it runs, and it ended with the command that started it, because the assistant closes the job of the command. Now it has a console without a window and leaves that job; where the job forbids it, the command says so. Not measured: which of the two cases Antigravity is.
- **L13 Second real trial with Antigravity on Windows (2026-12-30, the owner)**: the memory went to its project and the panel showed it by itself, the windows no longer blink, and reading or copying `.env` is refused. The page still did not open from Antigravity, although the command said so without warning that it was tied: the browser was started by the command and belonged to its job. On Windows the panel now opens its own page (`/api/open`), and `TestPanelStaysWithoutWindows` shows that a browser of the command ends with the job while one of the panel stays. Not measured: this last correction inside Antigravity, and Claude Code on Windows.
- **L14 Owner, 2026-12-30**: "LO de antigravity solo lo podré probar en linux de momento, aun asi construyelo para linux y windows. y claude code en windows dejalo fuera de momento." The trial of Claude Code on a real Windows computer leaves the backlog and stays unmeasured.
