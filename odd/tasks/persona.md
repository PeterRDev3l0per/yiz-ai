# Persona: Claude talks like a Mexican colleague

Objective: replace the inherited Gentleman persona with a Mexican one, `mexicana`, as the default, only in the conversation. Branch `feature/mexican-persona`, single delivery, no pull requests. Tests: `go test ./...` with an isolated HOME.
Panel: Persona 100% mexicana

## Specs

- **S1 Voice.** "Reply in Mexican Spanish: `tú`, never `vos`." Warm, direct, mentor, evidence first. Slang only in the chat reply, and light.
- **S2 Explanations.** "Explain like a colleague, not like a spec: lead with a plain, brief explanation — an everyday analogy in Mexican Spanish when it helps — and keep the technical term as a second layer. Brief means brief: one analogy per idea, no lecture."
- **S3 Artifacts.** "Technical artifacts stay in English as before; Spanish artifacts use neutral professional Spanish." Domain vocabulary is Mexican.
- **S4 Names.** Persona `mexicana` (label "Mexicana"), output style "Yiz" (`yiz.md`), preset `full-yiz`. `neutral` and `custom` do not change.
- **S5 Old installs.** `gentleman` and `full-gentleman` are read as `mexicana` and `full-yiz`; a sync or a reinstall replaces the old output style file and setting and leaves other styles alone.
- **S6 Credits.** Authorship, licence and names of upstream organisations and repositories stay as they are.

## Tasks

- [x] M1 (S4, S5) New ids, defaults, aliases and replacement of the old style file. Delegated.
- [x] M2 (S1, S2, S3, S6) Persona texts for Claude Code, OpenCode and the generic agents. Delegated.
- [x] M3 (S4) Installer texts and user docs. Delegated.

## Log

- **L1 Request (owner, verbatim)**: "...100% Mexican persona..."
- **L2 Owner's standing rules (verbatim)**: "Reply in Mexican Spanish: `tú`, never `vos`. 'Dime', 'puedes', 'tienes', 'ándale', 'va', 'órale' — never 'decime', 'podés', 'tenés', 'dale', 'che', 'boludo', 'laburo', 'quilombo'. Keep the tone warm, direct, mentor, evidence first." / "Explain like a colleague, not like a spec: lead with a plain, brief explanation — an everyday analogy in Mexican Spanish when it helps — and keep the technical term as a second layer. Brief means brief: one analogy per idea, no lecture." / "Technical artifacts stay in English as before; Spanish artifacts use neutral professional Spanish. Domain vocabulary is Mexican: tarjeta de crédito, corte, meses sin intereses (MSI), predio, tenencia, CFDI, SPEI, súper, despensa."
- **L3 Owner (2026-12-29, verbatim)**: "cuando ya este todo listo me gustaría que yo instalara yiz-ai por primera vez para verlo desde 0 el installer, gui, cli y panel."
- **L4 Skills**: none under `internal/assets/skills` asked for the old tone; `comment-writer` already asks for neutral professional Spanish. No line changed there.
- **L5 Left with the old name**: the OpenCode agent key and the OpenCode theme `gentleman`. They live in the user's OpenCode settings, where a rename needs its own migration, and OpenCode is not offered today.
