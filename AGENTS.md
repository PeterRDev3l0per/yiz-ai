# yiz-ai: guide for agents working on this repository

- Read `odd/tasks/` first: the open task document is the specification and the log.
- Before adding anything, ask whether a plain program can do it: the best feature spends no tokens. Otherwise spend as few as possible without losing quality. Results are the same for the same input, and every failure tells the agent how to correct it.
- Nothing depends on one model or harness. The owner's preferences and the knowledge of each project live in plain files and in yiz-brain, apart from the core, so the harness can change any day.
- Run tests only with an isolated HOME. Never run a build of this program against the real one.
- Work on a branch. `main` moves only by a fast-forward merge, with green tests and the owner's final OK. No pull requests. Push, tag or publish only when the owner asks for it; `scripts/ci.sh` runs here the checks that GitHub runs on each push.
- Commits follow Conventional Commits and carry no AI attribution.
- Code, comments and the instructions installed for Claude are written in English. The installer, its messages and the documentation are written in professional Spanish.
- Everything a person sees carries the yiz-ai name, logo and colors: installer, commands, panel, memory, themes, images and videos. This owner rule is not negotiable. The logo is `LOGO` in `internal/panel/web/scene.js` and the palette is Acero, in `internal/tui/styles`. Only license and authorship credits keep other names.
- The skills this program installs live in `internal/assets/skills`.
