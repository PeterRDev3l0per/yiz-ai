# Supported Agents

> [!NOTE]
> These docs track `main`, which may include unreleased changes. For the latest release, see the [v4.0.0 docs](https://github.com/Gentleman-Programming/gentle-ai/tree/v4.0.0/docs).

← [Back to README](../README.md)

Gentle AI configures agents you already have; it does not install an AI agent for you. ODD is the development workflow. Capabilities and delegation primitives depend on the client. [Usage](usage.md) covers installation and sync.

| Agent | ID | Integration notes |
| --- | --- | --- |
| <a id="claude-code"></a>Claude Code | `claude-code` | Task subagents, MCP, skills, output styles, skill-registry and review hooks |
| <a id="opencode"></a>OpenCode | `opencode` | Native task subagents, skills, MCP, managed review plugins and optional background policy |
| <a id="gemini-cli"></a>Gemini CLI | `gemini-cli` | Experimental native agents, skills and MCP |
| <a id="codex"></a>Codex | `codex` | Native multi-agent when available, solo fallback, skills and MCP |

## Agent guidance and ownership

Gentle AI installs or refreshes managed guidance, skills, and supported review agents for selected clients. Installing a single agent merges it into the recorded installed-agent selection; sync normally refreshes only that selection. `gentle-ai install --scope=workspace` places supported agent-scoped files in the project instead of the global agent configuration, while global-only settings remain global.

Delegated work stays focused: the parent supplies task context and exact relevant skill paths, then checks the outcome. A client without native delegation can perform smaller work inline; native availability does not grant permission for extra writes. Codex multi-agent execution depends on native tools and configuration. Review agents are separate from ordinary ODD implementation agents; RDD runs only under the user-owned switch and candidate consent when applicable.

## Client-specific details

- **Claude Code:** native Task subagents, and skill-registry startup hook.
- **OpenCode:** model discovery uses the active project's providers and tools. Optional background jobs are process-local and non-durable; do not use them for dependent work or parallel writers in one worktree. Managed launchers respect explicit background-off preferences; other launch paths use foreground fallback. See [OpenCode background subagents](opencode-profiles.md).
- **Gemini CLI:** guidance (persona, orchestrator, Engram protocol, routing, CodeGraph) is staged in `~/.gemini/gentle-ai/guidance.md`, which Gemini CLI does not load, and published as modules `~/.gemini/gentle-ai/NN-<section>.md`. `~/.gemini/GEMINI.md` starts with one Gentle AI block of `@./gentle-ai/NN-<section>.md` import lines, which Gemini CLI expands, followed by your own content; the block comes first because a stray backtick or unclosed code fence before it would make Gemini CLI ignore the imports. Install and sync first move the persona body and the marker sections older releases wrote into `GEMINI.md` to the staging file (the persona body is recognized by its fingerprints; other text stays), then republish the modules and rewrite only the import block, keeping the file mode; Gentle AI content that an older release put back after a downgrade moves again. Only modules recorded with their exact bytes in `~/.gemini/gentle-ai/.gentle-ai-modules.json` are rewritten or removed: your own files there stay, and a different file at a module path stops install and sync with an error naming it. Backups cover all of them, and a failed install or sync removes the modules it created. Uninstalling Gemini CLI removes the modules and import lines of the guidance it removes, preserving your content; guidance uninstall keeps (agent routing) stays imported, as it stayed in `GEMINI.md` before.

Model assignment is client-specific and applies to supported generic and review roles, not a formal development-phase matrix. Use the TUI **Configure Models** screen to inspect available roles, including Judgment Day review roles. Strict TDD is an independently configured ODD mode, not inferred from the presence of tests. ODD Explorer, Worker, and Verify are worker classes, not installed agents: Codex receives their model and reasoning effort as a routing table for `spawn_agent`, and Claude Code receives their model and effort as a routing table for the Agent tool `model` and `effort` parameters (effort needs Claude Code 2.1.292 or later). General delegation applies only to roles without their own assignment. For example, with General delegation set to `opus`/`low`, unassigned `odd-verify` gets `opus`/`low`; `odd-explorer` set to `haiku`/`default` keeps `haiku` and omits `effort`. Also omit `effort` if the Agent tool doesn't offer it. Run `gentle-ai doctor` for read-only installation diagnostics and `gentle-ai sync --dry-run` to preview managed updates. Uninstall previews and backs up managed configuration; it must preserve unrelated user files. [Full CLI guidance](usage.md#cli-commands).
