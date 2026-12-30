# Review an extension before installing it, without AI

Objective: `yiz-ai revisar` says whether a skill, plugin, MCP server or package is safe to install, in a few lines and without spending tokens. Branch `feature/review-extensions`, single delivery. Tests: `go test ./...` with an isolated HOME.
Panel: Revisar extensiones antes de instalarlas

## Specs

- **S1 Isolated download.** "Descarga a una carpeta aislada, sin ejecutar nada": a local folder, an https git repository, an npm package or a PyPI package. No hooks, filters, install scripts, credentials or submodules. Archives cannot write outside their folder. npm and PyPI files must match the fingerprint of their registry.
- **S2 What it looks for.** "programas que corren solos al instalar, lectura de llaves, envíos a internet, texto invisible e instrucciones para saltarse permisos". Also code hidden by encoding, programs already compiled, links that leave the folder, packages that are new, withdrawn or almost unused, and names that do not exist.
- **S3 Known flaws.** "Consulta fallas conocidas de sus dependencias, y usa SkillSpector si lo tienes": public dependency lists go to osv.dev. The dependencies of a local folder are never sent. SkillSpector can only ask for a decision, because it scored 100 on two skills that had been read by hand.
- **S4 Answer.** "Responde en unas 15 líneas: pasa, no pasa o decide tú, con archivo y línea." What was not read is said. The report never copies text from what it reads: that text could give orders to the assistant.
- **S5 Fingerprint.** "Guarda la huella de lo aprobado. `yiz-ai doctor` avisaría si una skill cambió después o si hay alguna sin revisar." Core skills and the owner's `~/yiz` are not reported.
- **S6 The owner decides.** "nada se instalaría sin tu sí": the command never installs. Approving is a separate command, and the assistants ask before running it.
- **S8 By itself.** "refuerza ese revisar para hacerlo mas autonomo e inteligente, sin perder calidad ni gasto de tokens": in Claude Code a hook reviews what a command would install before it runs, and tells the owner once about what was installed or changed by hand. Silence for ordinary commands and clean libraries. The owner's skills in `~/yiz` are read too, and appear only when something looks dangerous.
- **S7 No AI, any assistant.** Same content, same answer.

## Tasks

- [x] R1 (S1) Sources and safe extraction. Inline.
- [x] R2 (S2, S7) Rules. Inline.
- [x] R3 (S3) Known flaws and SkillSpector. Inline.
- [x] R4 (S5) Fingerprints and what is installed. Inline.
- [x] R5 (S4, S6) Command, doctor, security rule, permissions, help and docs. Inline.
- [x] R7 (S8) Hook, recogniser of install commands, notice, rules for libraries, settled versions, uninstall. Inline.
- [ ] R6 Rehearsal with real extensions, false alarms, full suite, independent check (Risk: item 2, security).

## Log

- **L1 Request (2026-12-30, owner, verbatim)**: "Si lo primordial es jamas introducir vulnerabilidades ni al instalar skills que justo creo teniamos una skill para revisar eso pero era muy compleja o gastaba muchos tokens." Then, on the proposal quoted in the specs: "sí, apruebo, constrúyelo en una rama y enséñamelo."
- **L2 Measured before**: SkillSpector reviewed 25 skills in 51 s without AI. The tokens go into reading its reports, from 13 KB with no findings to 4.4 MB. It depended on the assistant remembering the skill.
- **L3 First rehearsal (2026-12-30)**, isolated HOME, no SkillSpector. The owner's 22 skill folders: 22 PASA. Ten plugin copies: 4 PASA, 6 DECIDE TÚ (hooks, MCP servers, a remote install, assistant settings), 0 NO PASA. Public sources: `anthropics/skills` DECIDE TÚ in 8.0 s, one of its folders PASA in 1.6 s, `npm:@upstash/context7-mcp@2.2.5` PASA in 0.9 s, `pypi:requests==2.19.0` DECIDE TÚ for known flaws, an invented npm name refused. Every answer had 15 lines or fewer. Suite: 58 packages ok.
- **L4 Independent review, round 1 (2026-12-30)**: S1, S2, S4, S5 and S7 failed. Closed by class: configuration files with any name, form or encoding; everything outside a program's own download is read or reported; continued and split lines; size limits on every read and on git before writing files; links never followed; no name with spaces, system error or server address in the answer; the whole MCP entry, the execution bit and strict notes of Claude Code in the fingerprint; approvals compared with the whole fingerprint; sorted keys. Each case is a test. All 49 fixtures of the reviewer were replayed.
- **L5 Limits kept**: dependencies without an exact version are named as not reviewed; text built in pieces, a key read in one file and sent from another, paraphrased orders, compiled files and remote MCP servers cannot be judged by shape.
- **L6 Owner, same day, next work**: "si vamos por la de sub que serpia antigravity en cuanto termines todo lo que respecta la seguridad".
- **L7 Owner, same day, verbatim**: "aun asi refuerza ese revisar para hacerlo mas autonomo e inteligente, sin perder calidad ni gasto de tokens."
- **L8 Independent review, round 2 (2026-12-30)**: seven of the eleven findings still had gaps, and there were three regressions. Closed by class: programs named in any assistant setting, marketplace or OpenCode plugin; headers written in any YAML form; downloads saved in any way and run later; invisible letters counted by kind and by run; the list of files of a repository read as it arrives; names with many words hidden; a key that only opens a connection is not a key that is sent; `.git` read, but not counted as a change unless git would run something; a limit of 40 s for each review. The slowest file of the reviewer went from 39.7 s to 4.6 s. Each case is a test.
- **L9 Rehearsal of the hook (2026-12-30)**, isolated HOME, real registries. An ordinary command: 9 ms, no output. The first version blocked `vite` and `next`, so libraries got their own rules. 53 popular npm and PyPI packages after that: 41 silent, 8 sent to a settled version, 4 ask because they run something when they install, 0 blocked by mistake.
- **L10 Limits of the hook**: it recognises usual commands, not every way of downloading; `npm install` without names is not reviewed; only Claude Code lets yiz-ai stop a command. A program of the same user can write the list of approvals.
- **L11 Independent review, round 3 (2026-12-30)**, on `9b6e0a0cb`: S2, S5 and S8 failed. Closed by class, each with a test: (a) `.git` is judged by content: objects must match their own name, packs their mark, references their format; samples count in the fingerprint; whoever uses `.git/logs`, `objects` or `index` is asked about. (b) A shell reader follows `cd`, redirections, texts inside the line, substitutions and pipes, with the options of each program. (c) Another registry, `curl | sh`, and "clone and install" in one line always ask. (d) A local path is only trusted when git has it in the project. (e) The programs of what runs at once (`npx`, `uvx`) are judged as what runs by itself. (f) What a marketplace adds to a plugin is read. (g) Ranges are resolved to the version that would arrive. (h) The answer shows six reasons at most.
- **L12 Measured after round 3**: 53 popular packages: 41 silent, 8 sent to a settled version, 4 ask, none blocked by mistake. 42 more lines, mostly tools that run at once: the first version of the rule blocked `eslint`, `prettier` and `playwright`; three rules were refined and none is blocked now. 30 own skills and plugins: 23 pass, 7 ask, none blocked. Attack fixtures of rounds 1 and 2: none passes. `Find` ran 40 s of random input without a crash.
