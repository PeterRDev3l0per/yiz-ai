# Documents up to date, in the core

Objective: every project worked with yiz-ai ends with its documents telling the truth. Branch `feature/documents-core`, on top of `feature/review-extensions`, single delivery. Tests: `go test ./...` with an isolated HOME.
Panel: Documentos siempre al día

## Specs

- **S1 The rule comes in the core.** "si ese catch up de docs siempre debe hacerse para todos los proyectos trabajados con yiz-ai debe venir en su core." It is not negotiable and reaches every program.
- **S2 The skill comes with it.** "todo lo que tenga que ver con poner al dia toda la documentacion/tipos de docs existentes de un proyecto": `artifact-catchup`, without references to one owner or project. The one in `~/yiz` wins.
- **S3 Few words.** The rule is read in every session, so it is short. Only the main assistant carries it, because it makes the commits.

## Tasks

- [x] T1 (S1, S3) Contract in the guidance of the main assistant, with a test for every supported program. Inline.
- [x] T2 (S2) Generic skill, in every default list and in the picker. Inline.
- [x] T3 (S1, S2) Guide, list of pieces and backlog. Inline.

## Log

- **L1 Request (2026-12-30, owner, verbatim)**: "de hecho ese de aritfact catch up y todo lo qie tenga que ver con poner al dia toda la documentacion/tipos de docs existentes de un proyecto es una skill no neogociable, eso siempre se tiene que hacer, es parte de mantener al día cada proyecto que es tocado o modificado por LLMs, por harness etc, asegurate de que siempre se obedezca, de hecho ya la usamos? o no?" And then: "si ese catch up de docs siempre debe hacerse para todos los proyectos trabajados con yiz-ai debe venir en su core."
- **L2 Limit**: a rule can be ignored. A check in `yiz-ai guardia` needs the owner's approval, because it could stop commits.
