# Third-party notices

This copy of the Archify engine is distributed with yiz-ai. Archify's license and
historical MIT grants are described in LICENSE, NOTICE and LICENSE-MIT. The
sections about parts that yiz-ai removed were removed with them: see CHANGES.md.

## JetBrains Mono

Delivered Archify viewer artifacts embed the JetBrains Mono variable font
subsets served by Google Fonts. For characters covered by these subsets, font
selection does not depend on a network request or a locally installed copy.
Uncovered characters (including CJK) still use the system fallback stack;
browser and operating-system rasterization can differ.
JetBrains Mono is maintained at
[github.com/JetBrains/JetBrainsMono](https://github.com/JetBrains/JetBrainsMono)
and is distributed under the SIL Open Font License 1.1. The complete license
text is preserved in `assets/JetBrainsMono-OFL.txt` in the packaged Skill and
in the font CSS carried by standalone HTML and SVG exports.

## Shared HTML parser

Archify uses parse5 7.3.0 (MIT) and entities
6.0.1 (BSD-2-Clause), bundled into `shared/vendor/html-parser.mjs`. The parser is
not embedded in generated HTML. Pinned sources, rebuild instructions and the
complete licenses are in `shared/vendor/`.
