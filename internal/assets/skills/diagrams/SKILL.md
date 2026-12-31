---
name: diagrams
description: "Draw how a project works. Trigger: diagram, architecture, end-to-end flow, B2B, data model, diagrama, arquitectura, flujo, explicar el sistema."
license: MIT
metadata:
  author: yiz-ai
  version: "1.1"
---

You write a small JSON file with the facts and `yiz-ai diagrama` draws it: places, arrows, colors and brand are computed, without network. Never write SVG, HTML, Mermaid or coordinates by hand.

## Choose

| The question | Type |
| --- | --- |
| What parts does it have and how do they talk? | `architecture` |
| Who does what, step by step? Business, B2B, approvals, end to end | `workflow` |
| Who calls whom in one request? | `sequence` |
| Where does a piece of data come from and end? | `dataflow` |
| What tables are there? | `erd` |
| What states does one thing go through? | `lifecycle` |
| What types and contracts does the code have? | `class` |
| What is inside what? | `tree` |
| What happened or will happen, and when? | `timeline` |
| How long does each step take? | `waterfall` |
| How does the whole code connect? What breaks if this changes? | none: run `yiz-ai diagrama codigo` |

One diagram answers one question. To explain a whole product make a set, and no more than the reader needs: high-level architecture, the main end-to-end flow, the data, and one detailed architecture for each part that deserves it. Tell the user which ones you will make before you start.

## Steps

1. Read the facts in the code, the schema and the documents. Use CodeGraph when it is there. Draw only what you saw: ask about the rest or leave it out, and name a plan as a plan in the title.
2. Run `yiz-ai diagrama guia <type>`: a small example and its rules. Read only the types that you will use.
3. Write `docs/diagramas/<name>.json`, or where the project keeps its diagrams. Labels in the language of its documents, 2 to 4 words; the technical name goes in `sublabel`. For English add `"locale": "en"` to `meta`.
4. Run `yiz-ai diagrama docs/diagramas/<name>.json`. Add `--svg` when a document will show the image. An error names the place and its correction: fix that and repeat.
5. Check each name and arrow against its source once more, and look at the image when you can. Then tell the user where the page is: it opens in any browser, can be edited and exports PNG and SVG.

## The code of a project

`yiz-ai diagrama codigo [folder]` needs no JSON: it reads the index of CodeGraph and writes `docs/diagramas/codigo.html`, with a star map and a 3D tree. Never write or correct that page by hand. If the index is missing, the error gives the command that creates it. It leaves out tests and connections that only match by name, so a missing curve does not prove that something is unused: search the code before you say so.

## Rules

- Commit the JSON with the code and correct it when the system changes: it is the document. The page and the images come from it.
- No passwords, keys, internal addresses or personal data in a diagram.
- Without `yiz-ai diagrama`, or without Node for the diagrams that need it, say so instead of drawing by hand.
