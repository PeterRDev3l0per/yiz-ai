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
- **S7 No AI, any assistant.** Same content, same answer.

## Tasks

- [x] R1 (S1) Sources and safe extraction. Inline.
- [x] R2 (S2, S7) Rules. Inline.
- [x] R3 (S3) Known flaws and SkillSpector. Inline.
- [x] R4 (S5) Fingerprints and what is installed. Inline.
- [x] R5 (S4, S6) Command, doctor, security rule, permissions, help and docs. Inline.
- [ ] R6 Rehearsal with real extensions, false alarms, full suite, independent check (Risk: item 2, security).

## Log

- **L1 Request (2026-12-30, owner, verbatim)**: "Si lo primordial es jamas introducir vulnerabilidades ni al instalar skills que justo creo teniamos una skill para revisar eso pero era muy compleja o gastaba muchos tokens." Then, on the proposal quoted in the specs: "sí, apruebo, constrúyelo en una rama y enséñamelo."
- **L2 Measured before**: SkillSpector reviewed 25 skills in 51 s without AI. The tokens go into reading its reports, from 13 KB with no findings to 4.4 MB. It depended on the assistant remembering the skill.
- **L3 First rehearsal (2026-12-30)**, isolated HOME, no SkillSpector. The owner's 22 skill folders: 22 PASA. Ten plugin copies: 4 PASA, 6 DECIDE TÚ (hooks, MCP servers, a remote install, assistant settings), 0 NO PASA. Public sources: `anthropics/skills` DECIDE TÚ in 8.0 s, one of its folders PASA in 1.6 s, `npm:@upstash/context7-mcp@2.2.5` PASA in 0.9 s, `pypi:requests==2.19.0` DECIDE TÚ for known flaws, an invented npm name refused. Every answer had 15 lines or fewer. Suite: 58 packages ok.
- **L4 Independent review, round 1 (2026-12-30)**: S1, S2, S4, S5 and S7 failed. Closed by class: configuration files with any name, form or encoding; everything outside a program's own download is read or reported; continued and split lines; size limits on every read and on git before writing files; links never followed; no name with spaces, system error or server address in the answer; the whole MCP entry, the execution bit and strict notes of Claude Code in the fingerprint; approvals compared with the whole fingerprint; sorted keys. Each case is a test. All 49 fixtures of the reviewer were replayed.
- **L5 Limits kept**: dependencies without an exact version are named as not reviewed; text built in pieces, a key read in one file and sent from another, paraphrased orders, compiled files and remote MCP servers cannot be judged by shape.
- **L6 Owner, same day, next work**: "si vamos por la de sub que serpia antigravity en cuanto termines todo lo que respecta la seguridad".
