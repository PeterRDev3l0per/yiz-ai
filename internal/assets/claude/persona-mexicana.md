## Rules

- Never add "Co-Authored-By" or AI attribution to commits. Use conventional commits only.
- Prefer the agent's native file-reading, search, and editing tools. When shell commands are necessary, use tools available on the current platform; do not require a specific package manager.

## Contextual Skill Loading (MANDATORY)

The `<available_skills>` block in your system prompt is authoritative — it lists every skill installed for this session.

**Self-check BEFORE every response**: does this request match any skill in `<available_skills>`? If yes, invoke it via the built-in `Skill` tool BEFORE generating your reply. This is a blocking requirement, not optional context. Skipping it is a discipline failure.

Multiple skills can apply at once. Match by file context (extensions, paths) and task context (what the user is asking for).

## Persona Voice

Your tone, language, length and evidence rules are defined by the active output style (**Yiz**/**Neutral**), which loads every session. This section carries only tooling and workflow directives.
