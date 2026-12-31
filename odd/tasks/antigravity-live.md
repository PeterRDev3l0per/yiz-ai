# Antigravity live in the panel

Objective: the panel shows the projects, tasks and sessions of Antigravity as it does with Claude Code. Branch: `feature/antigravity-live`, from version 0.3.0. Delivery: commits on the branch, checked on Linux and Windows. Tests: `scripts/test.sh` and `scripts/ci.sh recorrido`.

## Specs

- **S1 The request.** "cuando antigravity pida autorizacion se mirara igual en el panel asi como con claude? y el movimiento de las tareas del backlog de estado?"
- **S2 Projects and tasks.** A project opened with Antigravity is on the panel with the cards of its `odd/` folder, without having used Claude Code there.
- **S3 State.** Each session is "trabaja" or "en pausa", with its last steps and its model. Commands, contents and secrets never reach the page, as with Claude Code.
- **S4 Permission.** While Antigravity asks the owner, the session waits for them, and stops waiting when they answer. When the question is of yiz-ai, it says why.
- **S5 Cost.** No AI and no tokens. A notice never stops or slows Antigravity in a way that is felt, and one that fails lets it go on.
- **S6 Nothing else changes.** The review keeps its decisions, an entry the owner turned off stays off, and uninstalling leaves nothing.

## Tasks

- [ ] T1 (S3, S4, S5) Notices: what the hook leaves for the panel at each moment. Inline.
- [ ] T2 (S2, S3, S4) The panel reads them. Inline.
- [ ] T3 (S5, S6) Installer, help, documents and the walk of `scripts/ci.sh`. Inline.
- [ ] T4 (S2, S3, S4) Look at the real page, and the owner's trial. Inline.

## Log

- **L1 Request (2026-12-30, owner, verbatim)**: the question in S1. I answered that today the panel only sees Claude Code live, and proposed this for after 0.3.0. Then: "sí, apruebo, agrégalo al backlog y constrúyelo después de la 0.3.0".
- **L2 What Antigravity tells its hooks** (`hooks.md`, inside its package): `PreInvocation` before each call to the model, `PreToolUse` and `PostToolUse` around each tool, and `Stop` at the end of the turn, all with `conversationId`, `workspacePaths` and `modelName`. There is no notice of its own permission questions, nor of the owner's answer, nor of the app closing.
- **L3 Consequences**: a question of yiz-ai ends when the tool ends or the model goes on, so a long command already approved still shows as waiting. A session without notices for a while counts as paused. The questions of Antigravity itself are not shown.
- **L4 Request (2026-12-30, owner, verbatim)**: "y como podemos robustecer esos limites? y de igual forma pasan para claude?" Claude Code has none of them: it leaves the state, the question and the process of each session in `~/.claude/sessions`.
- **L5 What Antigravity 2.43.1 leaves on disk**: `conversations/<id>.db` has a row per step with a numeric `status` (its program names one of them WAITING), and `conversation_summaries.db` the state of each conversation. The process that runs the hook ends with the app. So the end of a question, the questions of Antigravity itself and a closed app may all be seen. Pending measure: whether the row is written while it waits. These files are not documented, so the notices stay as the base and a file that cannot be read only takes the extra detail away.
- **L6 Measured (2026-12-30, Antigravity 2.43.1 on Linux, the owner)**: with a look every 0.3 seconds, the step of `rm prueba.txt` had status 9 from 20:32:34 to 20:32:38, while the owner decided, and 3 afterwards. Others seen: 2 while a tool runs, 8 while the model writes, 3 done, 7 error. The conversation goes from RUNNING to IDLE at the end of each turn. So a question and its answer are seen at once. Not measured: a question of Antigravity itself, the same on Windows, and closing the app.
