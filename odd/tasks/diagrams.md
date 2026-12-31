# Own diagrams, from a trimmed Archify

Objective: yiz-ai draws the diagrams that explain a product, with its own brand, without network and with few tokens. Branch `feature/diagrams`, from `main` at `4657afda4`. Delivery strategy: single delivery to `main` with the owner's OK. Tests: `go test ./...` with an isolated HOME; the ones that draw need Node 18 or newer.
Panel: Diagramas propios

## Specs

- **S1 What it is for.** "hacer que yiz-ai pueda ser mas autonomo y pueda facilitar el uso y creacion de diagramaas que expliquen coomo se ha diseñado un producto de software, como funciona, su e2e, arquitectura a high o detailed level, diagramas b2b, etc."
- **S2 Base.** "toma la verison mas actual y revisa que de ahi podemos tomar y nos da aporta valor a usarla": Archify 3.5.0, commit `4e9bcf344738`. "solo tomar lo mas esencial y adaptarlo al brand de yiz-ai". Its ten types, automatic layout, checks and export stay.
- **S3 What goes.** "claro quitando toda la capa de personalizacion que trae, telemetria y demas herramientas que no usaremos posiblemente": its brand, links and buttons, the update check, logos of other companies, visual presets, videos, slides, explainer pages and pull requests. Nothing that it makes or runs opens a connection.
- **S4 Brand.** Name, logo and Acero colors of yiz-ai, in Spanish by default. Licence and authorship credits stay, as the licence demands.
- **S5 Few tokens.** "hacer nuestra version mas optimizada para el ahorro de tokens sin perder el objetivo ni calidad el resultoad": a short skill, a guide of one type at a time, and errors that say how to correct the file.
- **S6 Any project.** "hacerlo parte del ecosistema de yiz-ai para que pueda usarlo en cualquier proyecto": a command of yiz-ai and a core skill.
- **S7 Code map and 3D.** Discarded by the owner (L9). The original words were: "USar modelado 3d, graficacion de grafos de lal conexion del codigo".

## Tasks

- [x] T1 (S2, S3) Trimmed engine in `internal/diagrams/engine`, with its licences and the list of changes. Inline. Commit `4c070bfb8`.
- [x] T2 (S3, S4) Page with the brand, the colors and the texts of yiz-ai. Inline. Commit `4c070bfb8`.
- [x] T3 (S5, S6) `yiz-ai diagrama`, with tests. Inline. Commit `4c070bfb8`.
- [x] T4 (S5, S6) Core skill `diagrams`. Inline. Same commit as this line.
- [x] T5 (S1) Guide, list of pieces and real diagrams of yiz-ai. Inline. Same commit as this line.

## Log

- **L1 Requests (2026-12-30, owner, verbatim)**: "para hacer diagramas esta archify, pero podemos hacerle un fork y solo tomar lo mas esencial y adaptarlo al brand de yiz-ai y revisar que no tenga cosas como telemetria u otras cosas inecesarias, y hacerlo parte del ecosistema de yiz-ai para que pueda usarlo en cualquier proyecto al momento de que el usuario quiera diagramar lo que sea respecto los proyectos." / "toma la verison mas actual y revisa que de ahi podemos tomar y nos da aporta valor a usarla" / "si la idea es hacer que yiz-ai pueda ser mas autonomo y pueda facilitar el uso y creacion de diagramaas que expliquen coomo se ha diseñado un producto de software, como funciona, su e2e, arquitectura a high o detailed level, diagramas b2b, etc. USar modelado 3d, graficacion de grafos de lal conexion del codigo y demas cosas que archify hace hoy en día, claro quitando toda la capa de personalizacion que trae, telemetria y demas herramientas que no usaremos posiblemente, ademas de hacer nuestra version mas optimizada para el ahorro de tokens sin perder el objetivo ni calidad el resultoad." Approval of the proposal: "sí, apruebo [...] construye los diagramas en una rama aparte."
- **L2 Measured**: the ten types need 173 files (6.7 MB) of the 29 MB of its skill. They draw without network in under 0.5 s each. An architecture of 7 parts takes 1.5 KB of input. No telemetry was found, only an update check.
- **L3 Code map**: its reader brings 12 MB more, 9.5 MB of them for TypeScript alone. CodeGraph, which the owner already has, gives the same facts for this repository: 12,417 functions and methods and 46,140 calls. Using it changes the source of the approved proposal, so he decides.
- **L4 Decisions in scope**: the page opens in dark, like the rest of yiz-ai. The engine fills in version, language, output and the height of each message, so a file holds only facts. Saving into the preview server of Archify was removed, because it does not exist here.
- **L5 Defects found by the checks**: a page error left by the removal of the styles; the image of a flow refused by a check of Archify that read only its first 4,000 letters. Both corrected.
- **L6 Verification**: the ten pages were used in a headless browser (shortcuts, search, edit, PNG, SVG, Excalidraw): 0 errors, 0 requests to the network, 0 texts with the old name. Full suite, `go vet` and the Windows build pass. In an isolated home, `sync` over an older installation adds the skill. Diagrams at the limits of the guides (14 parts, 14 messages, 8 tables) are legible; a flow of 12 steps gets tangled, so its guide asks for 10.
- **L7 Risk**: item 5 (delivery): the program needs Node only for `yiz-ai diagrama`; without it, the command says so and nothing else changes.
- **L8 Code map, mockup (2026-12-30)**: the owner asked to go on with the map, and CodeGraph is its source. Measured on this repository, only 10,348 of the 18,876 connections between files that are not tests are backed by an import (or by sharing a Go package); CodeGraph guesses the rest by name, such as a `push` of a list taken for a function called `push`. The map must draw only the backed ones and count an import as a connection. With that rule: 103 folders, 677 files, 7,374 functions and 317 connections between folders, 39 KB, read in 0.2 s. yiz-brain would read the index, since it already carries SQLite.
- **L9 Owner, 2026-12-30, discards S7 and T6**: the owner approved the mockup and soon after said "no espera ese diseño de 3d no me gusto, al las neuronas del panel ya no le movamos nada. ESas ya estaba bien hace rato como las dejamos en la uotima version, descarta ese rquerimiento". Nothing of the map was built and the panel has no change. The neurons of the memory stay as they are in 0.4.0.
