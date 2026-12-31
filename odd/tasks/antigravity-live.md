# Antigravity live in the panel

Objective: the panel shows the projects, tasks and sessions of Antigravity as it does with Claude Code. Branch: `feature/antigravity-live`, from version 0.3.0. Delivery: commits on the branch, checked on Linux and Windows. Tests: `scripts/test.sh` and `scripts/ci.sh recorrido`.
Panel: Antigravity en vivo en el panel

## Specs

- **S1 The request.** "cuando antigravity pida autorizacion se mirara igual en el panel asi como con claude? y el movimiento de las tareas del backlog de estado?"
- **S2 Projects and tasks.** A project opened with Antigravity is on the panel with the cards of its `odd/` folder, without having used Claude Code there.
- **S3 State.** Each session is "trabaja" or "en pausa", with its last steps and its model. Commands, contents and secrets never reach the page, as with Claude Code.
- **S4 Permission.** While Antigravity asks the owner, the session waits for them, and stops waiting when they answer. When the question is of yiz-ai, it says why.
- **S5 Cost.** No AI and no tokens. A notice never stops or slows Antigravity in a way that is felt, and one that fails lets it go on.
- **S6 Nothing else changes.** The review keeps its decisions, an entry the owner turned off stays off, and uninstalling leaves nothing.
- **S7 No conflicts.** "robustesamoslo lo mas que se pueda, tampoco nos metamos en problemas ni causemos conflictos en windows,linux con antigravity, solo hasta donde podamos hacerlo". The files of Antigravity are only read, for an instant and only while a session works; if one is busy, missing or different, the panel goes on with the notices.
- **S8 Say what is seen.** "hacer ese disclaimer de que si se peude ver y que no pra que l usuario lo vea, claro unicamente cuando use antigravity". The page tells what it shows of Antigravity and what it does not, only when there are sessions of Antigravity.

## Tasks

- [x] T1 (S3, S4, S5) Notices: what the hook leaves for the panel at each moment. Inline.
- [x] T2 (S2, S3, S4, S7) The panel reads them, and the state of a pending step. Inline.
- [x] T2b (S8) The note on the page. Inline.
- [x] T3 (S5, S6) Installer, help, documents and the walk of `scripts/ci.sh`. Inline.
- [x] T4 (S2, S3, S4) Look at the real page. Inline.
- [x] T5 (S2, S3, S4) The owner's trial with Antigravity, on Linux. On Windows he cannot try it for now; there it has only the tests of GitHub.

## Log

- **L1 Request (2026-12-30, owner, verbatim)**: the question in S1. I answered that today the panel only sees Claude Code live, and proposed this for after 0.3.0. Then: "sí, apruebo, agrégalo al backlog y constrúyelo después de la 0.3.0".
- **L2 What Antigravity tells its hooks** (`hooks.md`, inside its package): `PreInvocation` before each call to the model, `PreToolUse` and `PostToolUse` around each tool, and `Stop` at the end of the turn, all with `conversationId`, `workspacePaths` and `modelName`. There is no notice of its own permission questions, nor of the owner's answer, nor of the app closing.
- **L3 Consequences**: a question of yiz-ai ends when the tool ends or the model goes on, so a long command already approved still shows as waiting. A session without notices for a while counts as paused. The questions of Antigravity itself are not shown.
- **L4 Request (2026-12-30, owner, verbatim)**: "y como podemos robustecer esos limites? y de igual forma pasan para claude?" Claude Code has none of them: it leaves the state, the question and the process of each session in `~/.claude/sessions`.
- **L5 What Antigravity 2.43.1 leaves on disk**: `conversations/<id>.db` has a row per step with a numeric `status` (its program names one of them WAITING), and `conversation_summaries.db` the state of each conversation. The process that runs the hook ends with the app. So the end of a question, the questions of Antigravity itself and a closed app may all be seen. Pending measure: whether the row is written while it waits. These files are not documented, so the notices stay as the base and a file that cannot be read only takes the extra detail away.
- **L6 Measured (2026-12-30, Antigravity 2.43.1 on Linux, the owner)**: with a look every 0.3 seconds, the step of `rm prueba.txt` had status 9 from 20:32:34 to 20:32:38, while the owner decided, and 3 afterwards. Others seen: 2 while a tool runs, 8 while the model writes, 3 done, 7 error. The conversation goes from RUNNING to IDLE at the end of each turn. So a question and its answer are seen at once. Not measured: a question of Antigravity itself, the same on Windows, and closing the app.
- **L7 Request (2026-12-30, owner, verbatim)**: "si pues robustesamoslo lo mas que se pueda, tampoco nos metamos en problemas ni causemos conflictos en windows,linux con antigravity, solo hasta donde podamos hacerlo, sin embargo hacer ese disclaimer de que si se peude ver y que no pra que l usuario lo vea, claro unicamente cuando use antigravity." Added S7 and S8.
- **L8 Built (2026-12-30)**: `PreInvocation` and `Stop` run `yiz-ai panel aviso`, and the review leaves its notice after answering. The panel keeps them in `~/.yiz-ai/panel/antigravity`, only while it is on. `yiz-brain antigravity-waiting` reads the state of the last steps, so no dependency was added. The words of each step are the short summary that Antigravity writes for its own page, or the name of the file.
- **L9 Measured with the real programs in an isolated home, on Linux**: ten notices took 9 to 13 ms each; a look of the panel with one session, 13 to 33 ms. With a step in state 9 the session waits with the reason of yiz-ai, with state 2 it works, and once its process ends the session goes and the project stays. The page was rendered at 1440x860. Not measured: Antigravity itself running these notices, on Linux or Windows, and versions before 2.43.
- **L10 The page (2026-12-30)**: seen with the invented data of `scripts/demo.py`, which now include a session of Antigravity: it works, asks and its card goes to "Te toca a ti". The owner asked to push the branch "para que se pruebe en windows" and will install it from `main`: "instalare desde la rama main ya que haya quedado el releease final".
- **L11 Documents reviewed for 0.4.0**: README, the guides in `docs/` and their pictures and video, the README of yiz-brain, AGENTS.md, the backlog and the sheets with open tasks. Corrected: README, `uso.md`, `piezas.md`, the pictures, the video, the backlog and the sheets of the panel and of the automatic checks. The repository has no database, API or server documents of its own.
- **L12 Owner's trial on Linux (2026-12-30)**: with 0.4.0 installed, he asked Antigravity for something that needs permission and watched the panel: "ya lo probé en antigravity, sí mostró los tres cambios" (working, waiting for him, and no longer waiting once he answered). T5 is closed for Linux; on Windows nobody has watched it live.
- **L13 Second trial on Linux (2026-12-31, owner)**: with 0.5.0, four checks: a permission asked by yiz-ai, a command of its own, the map of the code asked in the chat, and closing the app, which takes its session off the panel. "Si todo funcionom". The button of the card led nowhere for him: see L11 of `panel.md`.
