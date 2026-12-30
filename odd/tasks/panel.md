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
- **S7 Read-only.** This delivery changes nothing on the machine. Approving, answering and "Empezar" from the panel are a separate task in `odd/backlog.md`, with their own brief: they open a way to run commands from a browser.

## Tasks

- [x] P1 (S2) Collector: sessions, projects, tasks, usage. Inline.
- [x] P2 (S2) `yiz-brain graph`: read-only memories and links. Inline.
- [x] P3 (S4, S6) Local server, access key, start and revive. Inline.
- [x] P4 (S1, S3, S5) The page, verified against the sketch with real screenshots. Inline.
- [x] P5 (S4) Installer, uninstaller and doctor know the panel. Inline.

## Log

- **L1 Request (2026-12-29, owner, verbatim)**: "sí, actualiza esas reglas y enséñame los cambios. Entonces ya no hay nada de gentle-ai, engram o relacionados? digamos ya todo lo nuevo incluyendo las memorias de esta sesion ya se estan guardando en yiz-ai? y que paso seguiria, lo el panel? ya que ya lo quieor ver en vivo"
- **L2 Order**: the view comes first because it is what he asked to see and it cannot change anything; acting (P6) opens a way to run commands from a browser and gets its own brief.
- **L3 Sources measured on his machine**: `~/.claude/sessions/*.json` (live sessions), `~/.claude/jobs/*/state.json` (what a background session needs), transcripts (context and last steps), `cachedUsageUtilization` in `~/.claude.json` (95 minutes old when read, so the status line also leaves its own fresh copy), `odd/tasks` and `openspec/changes` in each repository, and the yiz-brain database.
- **L4 Access (P3)**: the browser enters with a pass that works once and lasts a minute, not with the key: the address stays in the browser history and in the process list. Orders need the key in a header; the cookie only reads.
- **L5 Board (P1, P4)**: open cards without a change in 30 days go to the history as "sin moverse". On his machine that set aside 47 sheets inherited from gentle-ai and 4 old SDD changes, which hid the current work. Nothing is deleted.
- **L6 Owner (2026-12-29, verbatim)**: "cuando ya este todo listo me gustaría que yo instalara yiz-ai por primera vez para verlo desde 0 el installer, gui, cli y panel." So this delivery is not installed on his machine; he sees it from a separate build until the release.
