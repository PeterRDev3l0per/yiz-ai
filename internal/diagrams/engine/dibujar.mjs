#!/usr/bin/env node
// yiz-ai: the only entry of the engine. It draws one file, checks the page
// that it made and explains a failure in a few lines that say how to fix it.
//
//   node dibujar.mjs <type> <input.json> <output.html> [--svg]
import fs from 'node:fs';
import path from 'node:path';
import { spawnSync } from 'node:child_process';
import { fileURLToPath } from 'node:url';

const root = path.dirname(fileURLToPath(import.meta.url));
const [type, input, output, ...options] = process.argv.slice(2);
const LIMIT = 8;

function explain(diagnostics, fallback) {
  const seen = new Set();
  const lines = [];
  // A failed "if" of the schema only repeats the errors that it holds.
  const real = diagnostics.filter(item => item.code !== 'schema/if');
  for (const item of real.length ? real : diagnostics) {
    const fixes = (item.supportedFixes || []).filter(fix => typeof fix === 'string').slice(0, 2);
    const line = `- ${String(item.message).trim()}${fixes.length ? `\n  fix: ${fixes.join(' | ')}` : ''}`;
    if (!seen.has(line)) { seen.add(line); lines.push(line); }
  }
  const more = lines.length > LIMIT ? `\n- and ${lines.length - LIMIT} more` : '';
  process.stderr.write(`${lines.slice(0, LIMIT).join('\n') || fallback}${more}\n`);
  process.exit(1);
}

const env = { ...process.env, ARCHIFY_DIAGNOSTIC_FORMAT: 'json' };
const target = path.resolve(output);
const draft = path.join(path.dirname(target), `.${path.basename(target, '.html')}.${process.pid}.html`);
const clean = () => fs.rmSync(draft, { force: true });
process.on('exit', clean);

fs.mkdirSync(path.dirname(target), { recursive: true });
const drawn = spawnSync(process.execPath, [path.join(root, 'renderers', type, `render-${type}.mjs`), path.resolve(input), draft],
  { encoding: 'utf8', maxBuffer: 64 * 1024 * 1024, env });
if (drawn.status !== 0) {
  let diagnostics = [];
  try { diagnostics = JSON.parse(drawn.stderr.trim()).diagnostics || []; } catch { /* the raw text says it */ }
  explain(diagnostics, (drawn.stderr || String(drawn.error || '')).trim());
}

const { checkRenderOutputHtml } = await import('./renderers/shared/check-html.mjs');
const checked = checkRenderOutputHtml(fs.readFileSync(draft, 'utf8'), { file: draft });
if (!checked.ok) {
  const failed = (checked.checks || []).filter(check => !check.ok)
    .map(check => ({ message: `${check.name}: ${[].concat(check.details || []).slice(0, 3).join('; ')}` }));
  explain([...(checked.diagnostics || []), ...failed], 'the page did not pass its own check');
}

const made = [target];
if (options.includes('--svg')) {
  const { exportSvgArtifacts, SvgExportError } = await import('./renderers/shared/svg-export.mjs');
  const image = target.replace(/\.html$/, '');
  try {
    await exportSvgArtifacts({ type, input: path.resolve(input), output: image, html: fs.readFileSync(draft, 'utf8') });
    made.push(`${image}-light.svg`, `${image}-dark.svg`);
  } catch (error) {
    if (!(error instanceof SvgExportError)) throw error;
    explain(error.diagnostics || [], error.message);
  }
}
fs.renameSync(draft, target);
process.stdout.write(`${made.join('\n')}\n`);
