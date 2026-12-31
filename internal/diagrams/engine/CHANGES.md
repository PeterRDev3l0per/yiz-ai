# Changes that yiz-ai made to Archify

Origin: [Archify](https://github.com/tt-a1i/archify) 3.5.0, commit `4e9bcf344738`, Apache-2.0. `LICENSE`, `NOTICE`, `LICENSE-MIT` and `THIRD_PARTY_NOTICES.md` go with this copy, and every page carries them inside. yiz-ai is not related to the authors of Archify. The commit that brought the files left them unchanged, so `git log -p` on this folder shows every later change.

**Removed**

- Everything that opens a connection: the update check and the download of logos.
- Logos of other companies, the seven alternative styles with their font, video export, explainer pages, stories, pull requests, comparisons, the code analysis module, and the tool that starts a browser to measure Asian characters.
- Saving an edited page into the preview server of Archify; now it always writes a file.
- The footer, the links and the buttons of Archify, and every language but Spanish and English.
- The validators of the removed parts, from `renderers/shared/generated-validators.mjs`.

**Changed**

- `assets/template.html`: name, logo and Acero colors of yiz-ai; it opens in dark.
- `locales/*.json`: the name, and without the texts of what was removed.
- `renderers/shared/validator.mjs`: a wrong value is answered with the accepted ones.
- `renderers/shared/cli.mjs`: calls `defaults.mjs` before it validates.
- `renderers/shared/brand-marks.mjs`, `generated-brand-marks.mjs`, `check-html.mjs`, `svg-bake.mjs`, `renderers/tree/render-tree.mjs` and the import lines of the renderers: only what the removals needed.

**Added**

- `dibujar.mjs`: the only entry. It draws, checks the page and explains failures in a few lines.
- `renderers/shared/defaults.mjs`: fills in what the author would only repeat, such as the version, the language and the height of each message.

**Apart from this copy**

- `../codemap` draws the code of a project. It is written for yiz-ai: only the layouts of the star map and of the tree follow the code analysis module of Archify (MIT, `../codemap/LICENSE`). The facts come from CodeGraph and it needs neither Node nor three.js.

**To bring a newer version**: repeat the first commit with the files of that version, apply these changes again and run `go test ./internal/diagrams`.
