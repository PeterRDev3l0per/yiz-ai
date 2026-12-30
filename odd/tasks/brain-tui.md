# yiz-brain terminal interface with the yiz-ai look

Objective: `yiz-brain tui` looks like the yiz-ai installer and speaks Spanish. Branch `feature/brain-tui`, single delivery, no pull requests. Tests: `go test ./internal/tui`, run from `brain/`.

## Specs

- **S1 Same look.** "aaun abre con el diseño de engram, cuando debe ser el mimso que se mira en yiz-ai installer, panel o cli". Same logo, Acero palette, frame, titles, cursor and help line as `internal/tui`. The `brain` module cannot import those packages, so it holds a copy and a test compares it with the source.
- **S2 Language.** Visible text in professional Mexican Spanish. No screen names Engram.
- **S3 Narrow terminals.** Nothing is wider than the terminal and the logo falls back as in the installer.
- **S4 Same behaviour.** Keys, navigation and stored data do not change.

## Tasks

- [x] U1 (S1, S2, S3, S4) Restyle and translate every screen. Delegated. Commit: `feat(brain): give the terminal interface the yiz-ai look`.

## Log

- **L1 Request (2026-12-29)**: "tambien considera que el yiz-brain tui aaun abre con el diseño de engram, cuando debe ser el mimso que se mira en yiz-ai installer, panel o cli."
- **Evidence (2026-12-29)**: the new tests failed before the change and pass after it. Real screens of both programs compared side by side at 140x40 and 80x24.
- **Changed on purpose**: project and date of a memory moved to its second line, so that titles fit in 80 columns; the agent list shows one line per agent, without the English description.
- **Known**: the timeline does not scroll (its keys change a value that no view reads, as upstream), so a long one is cut in a short terminal. Error details that come from the store stay in English.
