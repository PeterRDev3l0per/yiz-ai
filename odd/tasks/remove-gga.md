# Remove GGA: yiz-ai installs only what is its own

Objective: yiz-ai no longer installs, configures, updates, checks or mentions GGA, an external program. Branch `feature/remove-gga`, single delivery, no pull requests. Tests: `go test ./...` with an isolated HOME.
Panel: Quitar GGA

## Specs

- **S1 No component.** `gga` leaves presets, catalog, menus, plan, install, sync, doctor, uninstall and help. `--component gga` gives the normal "unsupported component" error.
- **S2 Old installs.** The id is dropped when `~/.yiz-ai/state.json` is read. Sync, reinstall, doctor and uninstall keep working. The user's gga binary and files are never touched, and an older backup with gga files still restores.
- **S3 No updater.** GGA was the only tool it updated. "Actualizar herramientas" and "Actualizar y sincronizar" leave the menu, and the update code goes with them. `yiz-ai update` and `yiz-ai upgrade` leave the help; if typed, they explain how to update from the clone and exit 0.
- **S4 Tests.** Tests that only covered GGA go. Where it was just the sample, another component takes its place. New tests cover S2, S3 and that no shipped file mentions GGA.
- **S5 Nothing else changes.**

## Tasks

- [x] G1 (S1, S2) Component, state, restore and uninstall. Delegated.
- [x] G2 (S3) Menu, commands and updater. Delegated.
- [x] G3 (S4) Tests, docs and e2e. Delegated.
- [x] G4 Real runs in throwaway homes: new install, and the previous version upgraded.

## Log

- **L1 Request (2026-12-29, owner, verbatim)**: "sí, quita gga y anota el guardia propio en el backlog."
- **L2 Kept on purpose**: the retired id lives once in `internal/model/types.go`, for reading old states and restoring old backups on Windows; the state field `last_update_check` and the backup source "upgrade" still decode.
