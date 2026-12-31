# Panel: live view of the owner's work

Objective: a local page that shows sessions, projects, progress, usage and yiz-brain in real time, with the look of `docs/design/panel-sketch.html`. Branch `feature/panel`, single delivery, no pull requests. Tests: `go test ./...` with an isolated HOME; `brain/` is its own module.
Panel: Panel en tiempo real

## Specs

- **S1 Look.** The owner approved sketch 5: "este es el bueno". Scene, logo, colours, glass and motion are ported from the sketch, not redrawn.
- **S2 Real data only.** Sessions, context, progress, usage and memories come from files already on the machine. Nothing invented, no tokens spent, nothing sent out.
- **S3 Usage.** Subscription usage big at the top, context per session below.
- **S4 Lifecycle.** "si me agrada esa idea": one local process that starts after install and at login, every session silently checks and revives it, it never opens tabs, it stays on.
- **S5 Board.** "limpieando de forma inteligente el tablero": done cards stay 24 hours and then move to a searchable history per project; a card is done only with evidence; a session that waits or dies moves its card to "Te toca a ti"; clean-up of the backlog is only suggested; nothing is deleted.
- **S6 Local and private.** Loopback only, readable only by the owner's user, no external requests.
- **S7 Read-only.** This delivery changes nothing on the machine. The buttons of S8 keep it so.
- **S8 Buttons that give no orders.** "sí, apruebo, agrega los botones Responder y Empezar" (L10). "Responder" opens in claude.ai the session that waits; "Empezar" copies the phrase of a backlog task. "Abrir Antigravity" brings its app forward, and "Ver detalles" shows the session on the same page (L11).

## Tasks

- [x] P1 (S2) Collector: sessions, projects, tasks, usage. Inline.
- [x] P2 (S2) `yiz-brain graph`: read-only memories and links. Inline.
- [x] P3 (S4, S6) Local server, access key, start and revive. Inline.
- [x] P4 (S1, S3, S5) The page, verified against the sketch with real screenshots. Inline.
- [x] P5 (S4) Installer, uninstaller and doctor know the panel. Inline.
- [x] P6 (S7, S8) Buttons "Responder" and "Empezar". Inline. Same commit as this line.
- [x] P7 (S7, S8) Button "Abrir Antigravity" and the name "Ver detalles". Inline. Same commit as this line.
- [x] P8 (S8) The owner's trial of "Abrir Antigravity" on his desktop.
- [x] P9 (S8) The animation, the picture of the board, the video and its cover, recorded again with the new names. Same voice and music.

## Log

- **L1 Request (2026-12-29, owner, verbatim)**: "sí, actualiza esas reglas y enséñame los cambios. Entonces ya no hay nada de gentle-ai, engram o relacionados? digamos ya todo lo nuevo incluyendo las memorias de esta sesion ya se estan guardando en yiz-ai? y que paso seguiria, lo el panel? ya que ya lo quieor ver en vivo"
- **L2 Order**: the view comes first because it is what he asked to see and it cannot change anything; acting (P6) opens a way to run commands from a browser and gets its own brief.
- **L3 Sources measured on his machine**: `~/.claude/sessions/*.json` (live sessions), `~/.claude/jobs/*/state.json` (what a background session needs), transcripts (context and last steps), `cachedUsageUtilization` in `~/.claude.json` (95 minutes old when read, so the status line also leaves its own fresh copy), `odd/tasks` and `openspec/changes` in each repository, and the yiz-brain database.
- **L4 Access (P3)**: the browser enters with a pass that works once and lasts a minute, not with the key: the address stays in the browser history and in the process list. Orders need the key in a header; the cookie only reads.
- **L5 Board (P1, P4)**: open cards without a change in 30 days go to the history as "sin moverse". On his machine that set aside 47 sheets inherited from gentle-ai and 4 old SDD changes, which hid the current work. Nothing is deleted.
- **L6 Owner (2026-12-29, verbatim)**: "cuando ya este todo listo me gustaría que yo instalara yiz-ai por primera vez para verlo desde 0 el installer, gui, cli y panel." So this delivery is not installed on his machine; he sees it from a separate build until the release.
- **L7 Owner (2026-12-29, verbatim)**: "al abrir el panel se debe indexear o aparecer cada proyecto en el que historicamente se ha trabajaado asi como sus memorias no? ademas de momento algunas memoruas del tablero no las carga o muestra bien". Measured: 716 of 788 memories arrived cut at 700 characters, and projects older than 30 days were left out. Now the text travels whole, every project appears, and the scene brings the one that is chosen.
- **L8 Owner (2026-12-29, verbatim)**: "veo cada que una tarea se mueve de estado como que la vusta del tablero se buggea; cambia el color o cuerpo de las cajas de cada estado y asi como que luego se vuelve full transparente." Cause: the scene draws the glass of the columns and kept pointing to the elements that a repaint had replaced (5 of 6 lost). Every repaint now hands it the new ones: 0 lost in 235 frames while a card moved.
- **L9 Owner (2026-12-30, verbatim)**: "el aspecto visual de las neuronas en la memoria del panel a veces es dificil distinguirlas, hasta de que proyecto son, eso es po rel color blanco , entonces busca la forma de obscurecer las demas como haciendo foco en unas o agregar un poco de color para dsitinguir entre cada una, ya sea colores acorde la paleta o algo similar. MUESTRAME como quedaría el diseño de ese front antes de que lo implementes". He saw a mock-up with three designs and chose "con color y foco": blue, gold and violet, the colours of tempered steel, one per project, and what is not pointed at goes dark. The branches without memories are fainter. A project keeps its place, and with it its colour, in each browser. Checked on the real page at 1440x860 and 1440x900, 61 frames per second on this machine. Pointing also works from the buttons of the projects. The pictures of the README are new.
- **L10 Buttons (2026-12-30)**: approving inside the panel would let a local page authorize commands, to repeat what Claude Code already has: Remote Control forwards permission prompts and questions to claude.ai. The owner has it on for every session, and each one leaves its address in `bridgeSessionId` of `~/.claude/sessions/*.json`. He approved the way without orders: "sí, apruebo, agrega los botones Responder y Empezar". The field is not documented: only the exact form `session_…` is accepted, and without it the button is absent. Antigravity has no known address, so it keeps the notice.
- **L11 Antigravity (2026-12-31, owner, verbatim)**: "solo cuando pide mpermiso en el panel me sale el boton de "ver la sesion" pero segun yo no me lleva a ningun lado." It opened the details beside it, and its name promised another thing. The installed app (2.43.1) registers `antigravity://`, and its handler shows and focuses its window before reading the address. "sí, apruebo, agrega el botón Abrir Antigravity". The address has no route, since `open?prompt=` carries a text, and it is only offered for sessions of the desktop app. Seen in a headless browser at 1440 and 390 wide. There, a real press leaves the page without answering more presses; a page with nothing but that link does the same, so it comes from the browser, probably its own question before opening an app. Not tried: Windows.
- **L12 Real permission (2026-12-31)**: a session of Claude Code asked to delete an empty file; the panel showed it one second later with "Responder", the owner answered in claude.ai through that button, and the panel went back to work one second after Claude Code.
- **L13 Trial and documents (2026-12-31, owner)**: on his Linux desktop, with the invented data, "sí, la ventana de Antigravity pasó al frente". Documents reviewed before `main`: README, the guides in `docs/` with their pictures and video, the README of yiz-brain, AGENTS.md, the backlog and the sheets with open tasks. Corrected: `uso.md`, the animation, the board, the video, its cover, the backlog and the sheets of the panel and of Antigravity live. `scripts/demo.py` now gives its sessions Remote Control, so the pictures show "Responder".
