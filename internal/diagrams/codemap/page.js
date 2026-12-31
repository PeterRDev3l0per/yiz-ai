/* Draws the code of a project in two ways: a star map, with the parts around a
   circle and a curve for each file that uses another, and a tree, whose trunk is
   the part that the others use the most. The layouts follow the Atlas of
   Archify Code Analysis (see LICENSE); the facts come from the index of CodeGraph. */
(() => {
'use strict';
const D = JSON.parse(document.getElementById('data').textContent), P = D.parts, F = D.files, N = D.functions, L = D.links, I = D.imports;
const $ = id => document.getElementById(id), esc = s => String(s).replace(/[&<>"']/g, c => '&#' + c.charCodeAt(0) + ';');
const num = n => n.toLocaleString('es-MX'), many = (n, one, more) => `${num(n)} ${n === 1 ? one : more}`, base = p => p.split('/').pop();
const LONG = 100, TAU = Math.PI * 2, calm = matchMedia('(prefers-reduced-motion: reduce)').matches, narrow = matchMedia('(max-width:900px)');
const GOLD = '#e8bd7c', RED = '#e39aa4';
// the colours that steel takes when it is tempered
const STEEL = ['#6db9ff', '#8fa6ff', '#b59aff', '#d59bd6', '#e0a095', '#d9b98a', '#b9c9a0', '#8fd0c8'];
const rgb = h => [1, 3, 5].map(i => parseInt(h.slice(i, i + 2), 16));
const mix = t => { const x = t * STEEL.length, a = rgb(STEEL[x | 0]), b = rgb(STEEL[((x | 0) + 1) % STEEL.length]), k = x % 1; return '#' + a.map((v, i) => Math.round(v + (b[i] - v) * k).toString(16).padStart(2, '0')).join(''); };
const hue = P.map((_, i) => mix(i / P.length)), alpha = (h, a) => `rgba(${rgb(h)},${a})`;

/* ---- what uses what ---- */
const filesOf = P.map(() => []), fnsOf = F.map(() => []), out = F.map(() => []), into = F.map(() => []), importsOf = F.map(() => []);
F.forEach((f, i) => filesOf[f[1]].push(i)); N.forEach((n, i) => fnsOf[n[0]].push(i));
L.forEach(([a, b]) => { out[a].push(b); into[b].push(a); }); I.forEach(([a, p]) => importsOf[a].push(p));
const linesOf = P.map((_, p) => filesOf[p].reduce((t, f) => t + F[f][2], 0));
const pair = new Map(), users = P.map(() => new Set()), join = (a, b, f) => { if (a === b) return; const k = a + '>' + b; pair.set(k, (pair.get(k) || 0) + 1); users[b].add(f); };
L.forEach(([a, b]) => join(F[a][1], F[b][1], a)); I.forEach(([a, p]) => join(F[a][1], p, a));
const uses = P.map(() => []), usedBy = P.map(() => []);
for (const [k, w] of pair) { const [a, b] = k.split('>').map(Number); uses[a].push([b, w]); usedBy[b].push([a, w]); }
[...uses, ...usedBy].forEach(l => l.sort((x, y) => y[1] - x[1] || x[0] - y[0]));
const inCircle = new Set(D.circles.flatMap(c => c.files));

/* ---- one selection for both views ---- */
let sel = null, hover = null, view = 'star', lit = null, dirty = true;
function light(s) {
  if (!s) return null;
  const files = new Set(), parts = new Set(), links = new Set();
  const wire = (a, b) => links.add(a + '>' + b);
  if (s.kind === 'part') { parts.add(s.i); filesOf[s.i].forEach(f => { files.add(f); out[f].forEach(b => { if (F[b][1] !== s.i) { files.add(b); wire(f, b); } }); into[f].forEach(a => { if (F[a][1] !== s.i) { files.add(a); wire(a, f); } }); }); uses[s.i].concat(usedBy[s.i]).forEach(x => parts.add(x[0])); }
  if (s.kind === 'file' || s.kind === 'function') { const f = s.kind === 'file' ? s.i : N[s.i][0]; files.add(f); out[f].forEach(b => { files.add(b); wire(f, b); }); into[f].forEach(a => { files.add(a); wire(a, f); }); files.forEach(x => parts.add(F[x][1])); importsOf[f].forEach(p => parts.add(p)); }
  if (s.kind === 'circle') { const own = new Set(D.circles[s.i].files); own.forEach(f => { files.add(f); parts.add(F[f][1]); out[f].forEach(b => own.has(b) && wire(f, b)); }); }
  return { files, parts, links };
}
function choose(s) { sel = s; lit = light(s); side(); dirty = true; tree.mark(); }

/* ---- the panel says with words what the drawing shows ---- */
const row = (kind, i, name, note, color) => `<li><button class="row" data-kind="${kind}" data-i="${i}" style="--c:${color}"><i></i><b>${esc(name)}</b><span>${note}</span></button></li>`;
const list = (items, draw, max = 8) => `<ul>${items.slice(0, max).map(draw).join('')}</ul>${items.length > max ? `<p class="more">y ${num(items.length - max)} más</p>` : ''}`;
const colorOf = f => hue[F[f][1]], fnRow = i => row('function', i, N[i][1], many(N[i][3], 'línea', 'líneas'), N[i][3] >= LONG ? GOLD : colorOf(N[i][0]));
const longest = l => [...l].sort((a, b) => N[b][3] - N[a][3] || a - b);
function side() {
  const e = $('side'), back = '<button class="back" data-kind="all">← Todo el proyecto</button>'; e.scrollTop = 0;
  if (!sel) {
    const long = N.map((_, i) => i).filter(i => N[i][3] >= LONG), order = P.map((_, i) => i).sort((a, b) => users[b].size - users[a].size || linesOf[b] - linesOf[a]);
    const steps = [5, 10, 15, 20, 30, 40, 50, 60, 80, LONG, 150, 200, Infinity], bars = steps.map((s, i) => N.filter(n => n[3] < s && n[3] >= (steps[i - 1] || 0)).length), top = Math.max(...bars, 1);
    e.innerHTML = `<h2>Todo el proyecto</h2><div class="sum"><div><b>${num(F.length)}</b>archivos</div><div><b>${num(L.length + I.length)}</b>conexiones</div><div><b>${num(N.length)}</b>funciones</div><div><b>${num(P.length)}</b>partes</div></div>
<h3>Se usan en círculo: ${num(D.circles.length)}</h3>${D.circles.length ? '<p>Cambiar uno puede afectar a los demás del círculo.</p>' + list(D.circles.map((c, i) => [c, i]), ([c, i]) => row('circle', i, base(c.names[0]), many(c.names.length, 'pieza', 'piezas'), RED), 5) : '<p>No encontré ninguno.</p>'}
<h3>Funciones de ${LONG} líneas o más: ${num(long.length)}</h3>${long.length ? list(longest(long), fnRow, 6) : ''}
${N.length ? `<h3>Largo de las funciones</h3><div class="bars" role="img" aria-label="${num(long.length)} de ${num(N.length)} funciones tienen ${LONG} líneas o más">${bars.map((b, i) => `<i class="${steps[i] > LONG ? 'long' : ''}" style="height:${100 * Math.sqrt(b / top)}%"></i>`).join('')}</div><div class="axis"><span>1 línea</span><span>más de 200</span></div>` : ''}
<h3>Partes más usadas</h3>${list(order, p => row('part', p, P[p].name, many(users[p].size, 'archivo la usa', 'archivos la usan'), hue[p]), P.length)}
<h3>Qué deja fuera</h3><p>${many(D.tests, 'archivo de pruebas o ajeno', 'archivos de pruebas o ajenos')}, y ${many(D.guessed, 'par de archivos que solo coincide', 'pares de archivos que solo coinciden')} en un nombre. Si no hay una curva, no es prueba de que no se usen.</p>`;
  } else if (sel.kind === 'part') {
    const p = sel.i, link = ([q, w]) => row('part', q, P[q].name, many(w, 'conexión', 'conexiones'), hue[q]), big = [...filesOf[p]].sort((a, b) => into[b].length - into[a].length || F[b][2] - F[a][2]);
    e.innerHTML = `${back}<h2 class="code">${esc(P[p].name)}</h2><p class="path">${esc(P[p].path || '.')}/</p><p class="say">${users[p].size ? `Si la cambias, revisa ${many(users[p].size, 'archivo que la usa', 'archivos que la usan')}.` : 'Ninguna otra parte la usa. Puede ser un programa que se abre solo, o código que ya sobra.'}</p>
${usedBy[p].length ? `<h3>La usan</h3>${list(usedBy[p], link)}` : ''}${uses[p].length ? `<h3>Usa</h3>${list(uses[p], link)}` : ''}<h3>${many(filesOf[p].length, 'archivo', 'archivos')}, ${many(linesOf[p], 'línea', 'líneas')}</h3>${list(big, f => row('file', f, F[f][0].slice(P[p].path ? P[p].path.length + 1 : 0), many(into[f].length, 'lo usa', 'lo usan'), hue[p]), 14)}`;
  } else if (sel.kind === 'circle') {
    const c = D.circles[sel.i];
    e.innerHTML = `${back}<h2>Se usan en círculo</h2><p class="say">Cada pieza llega a las demás y regresa a sí misma. Para separarlas, busca la conexión que menos falta hace.</p><h3>${many(c.names.length, 'pieza', 'piezas')}</h3>${list(c.files, f => row('file', f, F[f][0], '', colorOf(f)), 30)}`;
  } else {
    const fn = sel.kind === 'function' ? N[sel.i] : null, f = fn ? fn[0] : sel.i, link = g => row('file', g, F[g][0], '', colorOf(g));
    e.innerHTML = `${back}<h2 class="code">${esc(fn ? fn[1] : base(F[f][0]))}</h2><p class="path">${esc(F[f][0])}${fn ? ':' + fn[2] : ''}</p>${fn ? `<p class="say">${many(fn[3], 'línea', 'líneas')}.${fn[3] >= LONG ? ' Es larga: cuesta más leerla y probarla.' : ''}</p>` : ''}
${fn ? `<h3>Está en</h3><ul>${row('file', f, base(F[f][0]), many(F[f][2], 'línea', 'líneas'), colorOf(f))}</ul>` : ''}<h3>Parte</h3><ul>${row('part', F[f][1], P[F[f][1]].name, '', colorOf(f))}</ul>${inCircle.has(f) ? `<h3>En círculo</h3><ul>${D.circles.map((c, i) => c.files.includes(f) ? row('circle', i, base(c.names[0]), many(c.names.length, 'pieza', 'piezas'), RED) : '').join('')}</ul>` : ''}
${into[f].length ? `<h3>Lo usan ${num(into[f].length)}</h3>${list(into[f], link)}` : '<h3>Nadie lo usa</h3><p>Al menos, no encontré una conexión comprobada.</p>'}${out[f].length || importsOf[f].length ? `<h3>Usa ${num(out[f].length + importsOf[f].length)}</h3>${out[f].length ? list(out[f], link) : ''}${importsOf[f].length ? list(importsOf[f], p => row('part', p, P[p].name, '', hue[p])) : ''}` : ''}${fnsOf[f].length ? `<h3>${many(fnsOf[f].length, 'función', 'funciones')}</h3>${list(longest(fnsOf[f]), fnRow, 12)}` : ''}`;
  }
}
const from = e => { const b = e.target.closest('[data-kind]'); if (!b) return false; choose(b.dataset.kind === 'all' ? null : { kind: b.dataset.kind, i: +b.dataset.i }); return true; };
$('side').onclick = e => { if (from(e)) $('side').querySelector('.back')?.focus({ preventScroll: true }); };
const fold = s => s.normalize('NFD').replace(/[\u0300-\u036f]/g, '').toLowerCase();
$('q').oninput = () => { const q = fold($('q').value.trim()), hits = []; if (q) { P.forEach((p, i) => fold(p.path || p.name).includes(q) && hits.push(['part', i, p.name, 'Parte'])); F.forEach((f, i) => fold(f[0]).includes(q) && hits.push(['file', i, f[0], 'Archivo'])); N.forEach((n, i) => fold(n[1]).includes(q) && hits.push(['function', i, n[1], 'Función de ' + base(F[n[0]][0])])); }
  const near = h => { const n = fold(base(h[2])); return n === q ? 0 : n.startsWith(q) ? 1 : 2; }; hits.sort((a, b) => near(a) - near(b));
  $('hits').hidden = !q; $('hits').innerHTML = hits.slice(0, 40).map(h => `<li><button data-kind="${h[0]}" data-i="${h[1]}"><b>${esc(h[2])}</b><small>${esc(h[3])}</small></button></li>`).join('') || '<li style="padding:8px 10px">Nada coincide.</li>'; };
const shut = () => { $('hits').hidden = true; };
$('hits').onclick = e => { if (from(e)) { $('q').value = ''; shut(); } }; $('q').onkeydown = e => { if (e.key === 'Enter') $('hits').querySelector('button')?.click(); };
addEventListener('pointerdown', e => { if (!e.target.closest('.find')) shut(); }); addEventListener('keydown', e => { if (e.key === 'Escape') { if (!$('hits').hidden) shut(); else choose(null); } });
const tip = (s, x, y) => { const e = $('tip'); if (!s) { e.hidden = true; return; } const f = s.kind === 'function' ? N[s.i][0] : s.i;
  e.innerHTML = s.kind === 'part' ? `<b>${esc(P[s.i].name)}</b><span>${many(filesOf[s.i].length, 'archivo', 'archivos')}; ${many(users[s.i].size, 'archivo la usa', 'archivos la usan')}</span>` : s.kind === 'file' ? `<b>${esc(F[f][0])}</b><span>${many(F[f][2], 'línea', 'líneas')}; ${many(into[f].length, 'archivo lo usa', 'archivos lo usan')}</span>` : `<b>${esc(N[s.i][1])}</b><span>${many(N[s.i][3], 'línea', 'líneas')}, en ${esc(base(F[f][0]))}</span>`;
  e.hidden = false; const w = $('stage').clientWidth, h = $('stage').clientHeight; e.style.transform = `translate(${Math.max(8, Math.min(w - e.offsetWidth - 8, x + 16))}px,${y + 20 + e.offsetHeight > h ? y - e.offsetHeight - 12 : y + 18}px)`; };
const same = (a, b) => a === b || a && b && a.kind === b.kind && a.i === b.i;
function sized(c) { const d = Math.min(devicePixelRatio || 1, 2), w = c.clientWidth, h = c.clientHeight; if (c.width !== Math.round(w * d) || c.height !== Math.round(h * d)) { c.width = Math.round(w * d); c.height = Math.round(h * d); } return [w, h, d]; }
/* names that would touch another one wait until there is room */
function labels(items) { const used = [], w = $('stage').clientWidth, h = $('stage').clientHeight; const spans = items.map(o => { const s = document.createElement('span'); s.textContent = o.text; s.className = o.cls || ''; s.style.visibility = 'hidden'; return s; }); $('names').replaceChildren(...spans);
  const size = spans.map(s => [s.offsetWidth, s.offsetHeight]);
  items.forEach((o, i) => { const [a, b] = size[i], x = o.x - a * o.ax, y = o.y - b * o.ay; if (x < 6 || y < 6 || x + a > w - 6 || y + b > h - 6 || used.some(u => x < u[0] + u[2] + 5 && x + a + 5 > u[0] && y < u[1] + u[3] && y + b > u[1])) return; used.push([x, y, a, b]); spans[i].style.transform = `translate(${x}px,${y}px)`; spans[i].style.visibility = ''; }); }

/* ---- star map ---- */
const star = (() => {
  const c = $('star'), x = c.getContext('2d'); let zoom = 1, pan = [0, 0], g = null;
  const GAP = 5, weight = F.map((_, i) => 1.4 + fnsOf[i].length * .55), whole = weight.reduce((a, b) => a + b, 0), slot = whole / 260, total = whole + P.length * GAP * slot / 4;
  const mid = [], span = [], arc = []; { let k = 0; P.forEach((_, p) => { const a = k; filesOf[p].forEach(f => { mid[f] = (k + weight[f] / 2) / total * TAU - Math.PI / 2; span[f] = weight[f] / total * TAU; k += weight[f]; }); arc[p] = [a / total * TAU - Math.PI / 2, k / total * TAU - Math.PI / 2]; k += GAP * slot / 4; }); }
  const center = p => (arc[p][0] + arc[p][1]) / 2, fnAngle = i => { const f = N[i][0], l = fnsOf[f]; return mid[f] + ((l.indexOf(i) + .5) / l.length - .5) * span[f] * .86; }, angle = N.map((_, i) => fnAngle(i));
  const reach = n => .05 + .95 * Math.sqrt(Math.min(n, 400) / 400);
  function shape() { const [w, h, d] = sized(c); g = { w, h, d, cx: w / 2 + pan[0], cy: h / 2 + pan[1], R: Math.max(60, Math.min(w, h) / 2 - (narrow.matches ? 34 : 64)) / 1.36 * zoom }; }
  const pt = (a, r) => [g.cx + Math.cos(a) * r * g.R, g.cy + Math.sin(a) * r * g.R];
  function curve(a, b, pa, pb) { const A = pt(a, .955), B = pt(b, .955), near = pa === pb, u = pt(center(pa), near ? .72 : .3), v = pt(center(pb), near ? .72 : .3); x.moveTo(...A); x.bezierCurveTo(...u, ...v, ...B); }
  function draw() {
    shape(); x.setTransform(g.d, 0, 0, g.d, 0, 0); x.clearRect(0, 0, g.w, g.h); const shown = lit || hover && light(hover), on = f => !shown || shown.files.has(f);
    x.lineWidth = 1; x.strokeStyle = 'rgba(134,169,207,.10)'; for (const r of [.42, .78, 1]) { x.beginPath(); x.arc(g.cx, g.cy, r * g.R, 0, TAU); x.stroke(); }
    x.globalCompositeOperation = 'lighter'; const faint = Math.max(.1, Math.min(.75, 170 / Math.max(L.length, 1)));
    P.forEach((_, p) => { x.beginPath(); for (const f of filesOf[p]) { for (const b of out[f]) if (!shown || !shown.links.has(f + '>' + b)) curve(mid[f], mid[b], p, F[b][1]); for (const q of importsOf[f]) curve(mid[f], center(q), p, q); } x.strokeStyle = alpha(hue[p], shown ? faint * .25 : faint); x.stroke(); });
    if (shown) { const width = shown.links.size > 150 ? 1 : 1.7; P.forEach((_, p) => { x.beginPath(); for (const k of shown.links) { const [a, b] = k.split('>').map(Number); if (F[a][1] === p) curve(mid[a], mid[b], p, F[b][1]); } x.lineWidth = width; x.strokeStyle = sel?.kind === 'circle' ? RED : alpha(hue[p], shown.links.size > 150 ? .42 : .85); x.stroke(); }); }
    x.globalCompositeOperation = 'source-over';
    // files, and their functions as rays: the longer the function, the longer the ray
    F.forEach((_, f) => { x.beginPath(); x.lineWidth = Math.max(1.2, Math.min(4, span[f] * g.R * .5)); x.moveTo(...pt(mid[f], .965)); x.lineTo(...pt(mid[f], 1)); x.strokeStyle = alpha(colorOf(f), on(f) ? .95 : .16); x.stroke(); });
    for (const hot of [false, true]) { x.beginPath(); N.forEach((n, i) => { if (on(n[0]) !== hot || n[3] >= LONG) return; x.moveTo(...pt(angle[i], 1.03)); x.lineTo(...pt(angle[i], 1.03 + .26 * reach(n[3]))); }); x.lineWidth = Math.max(.7, Math.min(2, zoom * .8)); x.strokeStyle = `rgba(169,189,209,${hot ? .5 : .08})`; x.stroke(); }
    N.forEach((n, i) => { if (n[3] < LONG) return; const e = pt(angle[i], 1.03 + .26 * reach(n[3])), k = on(n[0]); x.globalAlpha = k ? 1 : .13; x.beginPath(); x.moveTo(...pt(angle[i], 1.03)); x.lineTo(...e); x.lineWidth = 1.2; x.strokeStyle = GOLD; x.stroke(); x.beginPath(); x.arc(...e, Math.min(5, 2.3 * Math.sqrt(zoom)), 0, TAU); x.fillStyle = GOLD; x.fill(); }); x.globalAlpha = 1;
    if (sel?.kind === 'function') { const n = N[sel.i], e = pt(angle[sel.i], 1.03 + .26 * reach(n[3])); x.beginPath(); x.moveTo(...pt(angle[sel.i], 1.03)); x.lineTo(...e); x.lineWidth = 2; x.strokeStyle = '#fff'; x.stroke(); x.beginPath(); x.arc(...e, 6, 0, TAU); x.stroke(); }
    if (sel?.kind === 'file') { x.beginPath(); x.arc(...pt(mid[sel.i], .982), 6, 0, TAU); x.lineWidth = 2; x.strokeStyle = '#fff'; x.stroke(); }
    P.forEach((_, p) => { const strong = !shown || shown.parts.has(p); x.beginPath(); x.arc(g.cx, g.cy, 1.335 * g.R, arc[p][0], Math.max(arc[p][1], arc[p][0] + .004)); x.lineWidth = 2 + Math.min(4, Math.sqrt(users[p].size) * .45); x.strokeStyle = alpha(hue[p], strong ? 1 : .16); x.stroke(); });
    // names around the circle, the parts with more room first
    const placed = []; x.font = `500 ${narrow.matches ? 11 : 13}px 'JetBrains Mono',monospace`; x.textBaseline = 'middle';
    P.map((_, p) => p).sort((a, b) => (shown ? shown.parts.has(b) - shown.parts.has(a) : 0) || (arc[b][1] - arc[b][0]) - (arc[a][1] - arc[a][0])).forEach(p => { const a = center(p), at = pt(a, 1.335), w = x.measureText(P[p].name).width, r = 10 + 8 * Math.abs(Math.sin(a)), box = [at[0] + Math.cos(a) * (r + w / 2) - w / 2, at[1] + Math.sin(a) * r - 8, w, 16];
      if (box[0] < 4 || box[0] + box[2] > g.w - 4 || placed.some(o => box[0] < o[0] + o[2] + 8 && box[0] + box[2] + 8 > o[0] && box[1] < o[1] + o[3] && box[1] + box[3] > o[1])) return; placed.push(box); x.fillStyle = alpha(hue[p], !shown || shown.parts.has(p) ? 1 : .3); x.textAlign = 'left'; x.fillText(P[p].name, box[0], box[1] + 8); });
  }
  function pick(X, Y) { if (!g) return null; const dx = X - g.cx, dy = Y - g.cy, r = Math.hypot(dx, dy) / g.R; let a = Math.atan2(dy, dx); if (a < -Math.PI / 2) a += TAU; if (r < .9 || r > 1.55) return null; const p = P.findIndex((_, i) => a >= arc[i][0] - .006 && a <= arc[i][1] + .006); if (p < 0) return null; if (r > 1.31) return { kind: 'part', i: p };
    let f = -1, best = 1e9; for (const i of filesOf[p]) { const d = Math.max(0, Math.abs(mid[i] - a) - span[i] / 2); if (d < best) { best = d; f = i; } } if (r < 1.015 || !fnsOf[f].length) return { kind: 'file', i: f };
    let n = -1; best = 1e9; const near = 7 / (r * g.R); for (const i of fnsOf[f]) { const d = Math.abs(angle[i] - a), tall = 1.03 + .26 * reach(N[i][3]) + .02 >= r; const cost = (tall ? 0 : near) + d; if (cost < best) { best = cost; n = i; } } return best < near ? { kind: 'function', i: n } : { kind: 'file', i: f }; }
  return { c, draw, pick, drag(a, b) { pan = [pan[0] + a, pan[1] + b]; }, zoom(k, X, Y) { const z = Math.max(.6, Math.min(12, zoom * k)); k = z / zoom; const w = c.clientWidth / 2, h = c.clientHeight / 2; X ??= w; Y ??= h; pan = [(pan[0] + w - X) * k + X - w, (pan[1] + h - Y) * k + Y - h]; zoom = z; }, fit() { zoom = 1; pan = [0, 0]; }, turn(a, b) { pan = [pan[0] - a * 60, pan[1] - b * 60]; } };
})();

/* ---- the tree ---- */
const tree = (() => {
  const c = $('tree'); let gl = null, ready = false, yaw = .5, tilt = .12, far = 1, spin = !calm, grow = calm ? 1.01 : 0, S = null;
  const seeded = s => { let t = (s + 0x6d2b79f5) >>> 0; return () => { t = (t + 0x6d2b79f5) >>> 0; let r = Math.imul(t ^ (t >>> 15), 1 | t); r ^= r + Math.imul(r ^ (r >>> 7), 61 | r); return ((r ^ (r >>> 14)) >>> 0) / 4294967296; }; };
  const weight = P.map((_, p) => users[p].size * 9 + Math.sqrt(linesOf[p]));
  const bell = r => Math.sqrt(-2 * Math.log(Math.max(1e-6, r()))) * Math.cos(TAU * r());
  function plan() {
    const n = P.length, reach = P.map((_, p) => { const s = new Set([p]), t = [p]; while (t.length) for (const [a] of usedBy[t.pop()]) if (!s.has(a)) { s.add(a); t.push(a); } return s.size - 1; });
    // height: the longest chain of uses below a part, with each circle folded into one point
    const comp = Array(n).fill(-1), size = []; { let k = 0; const id = Array(n).fill(-1), low = [], st = [], on = []; const go = v => { id[v] = low[v] = k++; st.push(v); on[v] = true; for (const [w] of uses[v]) if (id[w] < 0) { go(w); low[v] = Math.min(low[v], low[w]); } else if (on[w]) low[v] = Math.min(low[v], id[w]); if (low[v] === id[v]) { let w, m = 0; do { w = st.pop(); on[w] = false; comp[w] = size.length; m++; } while (w !== v); size.push(m); } }; P.forEach((_, v) => id[v] < 0 && go(v)); }
    const height = size.map(() => 0); size.forEach((_, k) => P.forEach((_, p) => { if (comp[p] === k) for (const [b] of uses[p]) if (comp[b] !== k) height[k] = Math.max(height[k], height[comp[b]] + 1); }));
    const trunk = P.map((_, i) => i).sort((a, b) => reach[b] - reach[a] || users[b].size - users[a].size || linesOf[b] - linesOf[a])[0];
    // each part joins the tree by its strongest use of a part that is already in it
    const up = Array(n).fill(-1), root = Array(n).fill(-1), order = [], inside = new Set(), add = (p, q) => { up[p] = q; root[p] = q < 0 ? p : root[q]; inside.add(p); order.push(p); };
    const branch = () => { for (;;) { let b = null; P.forEach((_, p) => { if (!inside.has(p)) for (const [q, w] of uses[p]) if (inside.has(q) && (!b || w > b[2] || w === b[2] && reach[q] > reach[b[1]])) b = [p, q, w]; }); if (!b) return; add(b[0], b[1]); } };
    add(trunk, -1); branch(); while (inside.size < n) { const rest = P.map((_, i) => i).filter(i => !inside.has(i)), low = rest.filter(i => !uses[i].some(([q]) => comp[q] !== comp[i])); add((low.length ? low : rest).sort((a, b) => reach[b] - reach[a] || linesOf[b] - linesOf[a])[0], -1); branch(); }
    const rank = Array(n).fill(0); order.forEach(p => { if (up[p] >= 0) rank[p] = comp[p] === comp[up[p]] ? rank[up[p]] + 1 : Math.max(rank[up[p]] + 1, height[comp[p]] - height[comp[root[p]]]); });
    const kids = P.map(() => []); order.forEach(p => up[p] >= 0 && kids[up[p]].push(p));
    const H = 1.7, STEP = .62, level = r => r ? H + .2 + (r - 1) * STEP : 0, wide = r => [0, 1.75, 2.15, 2, 1.65, 1.25][Math.min(r, 5)] * (n > 24 ? 1.12 : 1), at = Array(n), top = level(Math.max(...rank, 1)) + .5; at[trunk] = [0, H, 0];
    const weigh = p => Math.sqrt(linesOf[p] + 400) + kids[p].reduce((s, k) => s + weigh(k), 0);
    const place = (p, a0, a1) => { const l = [...kids[p]].sort((a, b) => weigh(b) - weigh(a) || a - b), seq = []; while (l.length) { seq.push(l.shift()); if (l.length) seq.push(l.pop()); } const t = seq.reduce((s, k) => s + weigh(k), 0) || 1; let a = a0; seq.forEach((k, i) => { const s = (a1 - a0) * weigh(k) / t, r = seeded(k * 7919 + 13), m = a + s / 2, R = wide(rank[k]) * (.84 + .3 * r()); at[k] = [Math.cos(m) * R, level(rank[k]) + (i % 2 ? .33 : -.15) + (r() - .5) * .3, Math.sin(m) * R]; place(k, a, a + s); a += s; }); };
    place(trunk, 0, TAU); const alone = P.map((_, i) => i).filter(i => !at[i] && up[i] < 0); alone.forEach((p, i) => { const a = Math.PI * .25 + i / alone.length * TAU; at[p] = [Math.cos(a) * 2.3, .2, Math.sin(a) * 2.3]; place(p, a - .5, a + .5); });
    return { trunk, up, at, H, top, wide: Math.max(1.1, ...at.map(o => Math.hypot(o[0], o[2]))) + .5 };
  }
  const CODE = [`attribute vec3 p;attribute vec4 c;attribute vec2 s;attribute float m;uniform mat4 M;uniform float g,k,d;varying vec4 v;void main(){float a=clamp((g-s.y)/.15,0.,1.);gl_Position=M*vec4(p,1.);gl_PointSize=max(1.,s.x*k*a/gl_Position.w);v=vec4(c.rgb,c.a*a*mix(1.,mix(.06,1.3,m),d));}`, `precision mediump float;varying vec4 v;uniform float dot_;void main(){float d=length(gl_PointCoord-.5),a=dot_>.5?smoothstep(.5,.05,d):1.;gl_FragColor=vec4(v.rgb*(.8+.7*dot_*smoothstep(.25,0.,d)),a*v.a);}`];
  function build() {
    gl = c.getContext('webgl', { antialias: true, preserveDrawingBuffer: true }); ready = true; if (!gl) return;
    const T = plan(), pos = [], col = [], siz = [], file = [], part = [], fileAt = [], fnAt = []; S = { T, file, part, fileAt, fnAt };
    const put = (x, y, z, h, a, s, f, p) => { pos.push(x, y, z); col.push(h[0] / 255, h[1] / 255, h[2] / 255, a); siz.push(s, Math.min(1, Math.max(0, (y + .3) / (T.top + .3))) * .85); file.push(f); part.push(p); };
    const calmer = P.map((_, p) => Math.max(.3, Math.min(1, Math.sqrt(130 / filesOf[p].reduce((t, f) => t + fnsOf[f].length, 1))))), pale = (h, k) => rgb(h).map(v => v + (235 - v) * k), bloom = (f, x, y, z, R) => { fileAt[f] = [x, y, z]; const r = seeded(f * 31 + 7), p = F[f][1]; for (const i of fnsOf[f]) { const long = N[i][3] >= LONG, q = [x + bell(r) * R * .5, y + bell(r) * R * .5, z + bell(r) * R * .5]; fnAt[i] = q; put(...q, long ? rgb(GOLD) : pale(hue[p], .22), long ? .95 : .9 * calmer[p], long ? 5 + Math.min(9, Math.sqrt(N[i][3]) * .32) : 2.5 + Math.sqrt(N[i][3]) * .32, f, p); } for (let k = Math.min(900, Math.ceil(F[f][2] / 5)); k-- > 0;) put(x + bell(r) * R * .9, y + bell(r) * R * .9, z + bell(r) * R * .9, rgb(hue[p]), (.2 + r() * .14) * calmer[p], 1.4 + r() * 1.5, f, p); };
    const girth = y => .27 - .13 * y / T.H; [...filesOf[T.trunk]].sort((a, b) => F[b][2] - F[a][2]).forEach((f, k, l) => { const y = .12 + (k + .5) / l.length * (T.H - .18), a = k * 2.39996, R = girth(y) * .55; bloom(f, Math.cos(a) * R, y, Math.sin(a) * R, .06 + .0012 * Math.sqrt(F[f][2])); });
    { const r = seeded(99), bark = pale(hue[T.trunk], .5); for (let k = 0; k < 5200; k++) { const y = r() * T.H, a = r() * TAU, R = girth(y) * (.7 + r() * .35) + (y < .25 ? (.25 - y) * 1.4 * r() : 0); put(Math.cos(a) * R, y, Math.sin(a) * R, bark, .5, 1.2 + r() * 1.1, -1, T.trunk); } }
    P.forEach((_, p) => { if (p === T.trunk) return; const l = [...filesOf[p]].sort((a, b) => F[b][2] - F[a][2]), R = .2 + .0046 * Math.sqrt(linesOf[p]), o = T.at[p]; l.forEach((f, k) => { const u = Math.acos(1 - 2 * (k + .5) / l.length), t = k * 2.39996, d = l.length === 1 ? 0 : R * .62 * Math.cbrt((k + 1) / l.length); bloom(f, o[0] + d * Math.sin(u) * Math.cos(t), o[1] + d * Math.cos(u) * .8, o[2] + d * Math.sin(u) * Math.sin(t), .075 + .0026 * Math.sqrt(F[f][2])); }); });
    const bez = (a, b, q, d, t) => a.map((v, i) => { const s = 1 - t; return s * s * s * v + 3 * s * s * t * b[i] + 3 * s * t * t * q[i] + t * t * t * d[i]; });
    P.forEach((_, p) => { const q = T.up[p]; if (q < 0) return; const to = T.at[p], a = q === T.trunk ? [to[0] * .08, T.H - .12, to[2] * .08] : T.at[q], dx = (to[0] - a[0]) * .45, dz = (to[2] - a[2]) * .45, b = [a[0] + dx * .3, a[1] + (to[1] - a[1]) * .55 + .12, a[2] + dz * .3], e = [to[0] - dx * .35, to[1] - .22, to[2] - dz * .35], w = pair.get(p + '>' + q) || 1, r = seeded(p * 104729), h = pale(hue[p], .3), thick = .01 + .008 * Math.sqrt(w); for (let k = Math.min(1500, 160 + 26 * w); k-- > 0;) { const t = r(), v = bez(a, b, e, to, t), s = thick * (1 - .55 * t); put(v[0] + bell(r) * s, v[1] + bell(r) * s, v[2] + bell(r) * s, h, .5, 1.1 + r() * 1.1, -1, p); } });
    { const r = seeded(7); for (let k = 0; k < 900; k++) { const a = r() * TAU, R = Math.sqrt(r()) * 2.8; put(Math.cos(a) * R, -.01, Math.sin(a) * R, [134, 169, 207], .14, 1.2, -1, -1); } }
    S.points = file.length;
    // thin lines: the other uses between parts
    S.wires = []; for (const [k, w] of pair) { const [a, b] = k.split('>').map(Number); if (T.up[a] === b) continue; const A = T.at[a], B = b === T.trunk ? [0, T.H * .8, 0] : T.at[b], m = [(A[0] + B[0]) / 2 * 1.12, (A[1] + B[1]) / 2 + .28, (A[2] + B[2]) / 2 * 1.12], from_ = file.length; let last = null; for (let i = 0; i <= 14; i++) { const t = i / 14, v = A.map((s, j) => (1 - t) * (1 - t) * s + 2 * t * (1 - t) * m[j] + t * t * B[j]); if (last) { put(...last, rgb(hue[a]), .07 + Math.min(.12, w * .006), 1, -1, a); put(...v, rgb(hue[a]), .07 + Math.min(.12, w * .006), 1, -1, a); } last = v; } S.wires.push([a, b, from_, file.length]); }
    S.count = file.length;
    const prog = gl.createProgram(); CODE.forEach((s, i) => { const o = gl.createShader(i ? gl.FRAGMENT_SHADER : gl.VERTEX_SHADER); gl.shaderSource(o, s); gl.compileShader(o); if (!gl.getShaderParameter(o, gl.COMPILE_STATUS)) console.error(gl.getShaderInfoLog(o)); gl.attachShader(prog, o); }); gl.linkProgram(prog); gl.useProgram(prog);
    const feed = (name, data, n) => { const b = gl.createBuffer(), l = gl.getAttribLocation(prog, name); gl.bindBuffer(gl.ARRAY_BUFFER, b); gl.bufferData(gl.ARRAY_BUFFER, data, gl.STATIC_DRAW); gl.enableVertexAttribArray(l); gl.vertexAttribPointer(l, n, gl.FLOAT, false, 0, 0); return b; };
    feed('p', new Float32Array(pos), 3); feed('c', new Float32Array(col), 4); feed('s', new Float32Array(siz), 2); S.marks = new Float32Array(S.count).fill(1); S.buffer = feed('m', S.marks, 1); S.u = {}; for (const k of ['M', 'g', 'k', 'd', 'dot_']) S.u[k] = gl.getUniformLocation(prog, k); gl.enable(gl.BLEND); gl.blendFunc(gl.SRC_ALPHA, gl.ONE); mark();
  }
  function mark() { if (!S) return; const one = sel && lit; for (let i = 0; i < S.points; i++) { const f = S.file[i], p = S.part[i]; S.marks[i] = !one ? 1 : f >= 0 ? sel.kind === 'part' ? F[f][1] === sel.i ? 1 : lit.files.has(f) ? .75 : 0 : lit.files.has(f) ? 1 : 0 : p >= 0 && lit.parts.has(p) && sel.kind !== 'circle' ? .5 : 0; }
    for (const [a, b, from_, to] of S.wires) S.marks.fill(!one ? 1 : sel.kind === 'part' && (a === sel.i || b === sel.i) ? 6 : 0, from_, to); gl.bindBuffer(gl.ARRAY_BUFFER, S.buffer); gl.bufferData(gl.ARRAY_BUFFER, S.marks, gl.DYNAMIC_DRAW); dirty = true; }
  let M = null; const see = v => { const q = [0, 1, 2, 3].map(r => M[r] * v[0] + M[r + 4] * v[1] + M[r + 8] * v[2] + M[r + 12]); return [(q[0] / q[3] + 1) / 2 * c.clientWidth, (1 - q[1] / q[3]) / 2 * c.clientHeight, q[3]]; };
  function draw() {
    if (!ready) build(); if (!gl) { $('names').innerHTML = '<span style="transform:translate(24px,24px)">Este navegador no puede mostrar 3D. El mapa de estrellas dice lo mismo.</span>'; return; }
    const [w, h, d] = sized(c), { T } = S, f = 1 / Math.tan(.33), y0 = T.top * .47, spread = Math.max(T.top * 1.02, T.wide * 2 * h / w), D_ = spread * f * .62 * far + 1.2, cy = Math.cos(yaw), sy = Math.sin(yaw), ct = Math.cos(tilt), st = Math.sin(tilt), n = .05, z = 100, A = (z + n) / (n - z), B = 2 * z * n / (n - z), s = f * h / w;
    // the camera turns around the axis of the tree
    const V = [cy, st * sy, ct * sy, 0, 0, ct, -st, 0, -sy, st * cy, ct * cy, 0, 0, -ct * y0, st * y0 - D_, 1]; M = [0, 4, 8, 12].flatMap(i => [s * V[i], f * V[i + 1], A * V[i + 2] + B * V[i + 3], -V[i + 2]]);
    gl.viewport(0, 0, c.width, c.height); gl.clearColor(.0275, .047, .078, 1); gl.clear(gl.COLOR_BUFFER_BIT); gl.uniformMatrix4fv(S.u.M, false, M); gl.uniform1f(S.u.g, grow); gl.uniform1f(S.u.k, d * h / 74); gl.uniform1f(S.u.d, sel ? 1 : 0); gl.uniform1f(S.u.dot_, 0); gl.drawArrays(gl.LINES, S.points, S.count - S.points); gl.uniform1f(S.u.dot_, 1); gl.drawArrays(gl.POINTS, 0, S.points);
    if (grow > .9) labels([...P.map((_, p) => p).sort((a, b) => (lit ? lit.parts.has(b) - lit.parts.has(a) : 0) || (b === T.trunk) - (a === T.trunk) || weight[b] - weight[a]).filter((p, i) => i < 22 / far || lit && lit.parts.has(p)).map(p => { const o = p === T.trunk ? [0, T.H * .32, 0] : T.at[p], R = p === T.trunk ? .2 : .16 + .0046 * Math.sqrt(linesOf[p]), q = see([o[0], o[1] + R, o[2]]); return { text: P[p].name, x: q[0], y: q[1], ax: .5, ay: 1, cls: sel?.kind === 'part' && sel.i === p ? 'on' : lit && !lit.parts.has(p) ? 'off' : '' }; })]); else $('names').replaceChildren();
  }
  function pick(X, Y) { if (!M) return null; let best = null, near = 11; const test = (v, s) => { if (!v) return; const q = see(v), e = Math.hypot(q[0] - X, q[1] - Y); if (e < near) { near = e; best = s; } }; S.fnAt.forEach((v, i) => test(v, { kind: 'function', i })); if (!best) { near = 26; S.fileAt.forEach((v, i) => test(v, { kind: 'file', i })); } return best; }
  return { c, draw, pick, mark, drag(a, b) { spin = false; yaw -= a * .006; tilt = Math.max(-.25, Math.min(1.35, tilt + b * .005)); }, zoom(k) { far = Math.max(.25, Math.min(2.2, far / k)); }, fit() { yaw = .5; tilt = .12; far = 1; }, turn(a, b) { spin = false; yaw += a * .15; tilt = Math.max(-.25, Math.min(1.35, tilt - b * .1)); }, step(t) { if (!ready || !gl) return; if (grow < 1) { grow = Math.min(1.01, grow + t / 1.8); dirty = true; } else if (spin && !hover && !sel) { yaw += t * .07; dirty = true; } }, still(a) { spin = false; grow = 1.01; if (a != null) yaw = a; dirty = true; } };
})();

/* ---- hands on it ---- */
const now = () => view === 'star' ? star : tree, points = new Map(); let moved = 0;
for (const v of [star, tree]) { const c = v.c, where = e => { const b = c.getBoundingClientRect(); return [e.clientX - b.left, e.clientY - b.top]; };
  c.onpointerdown = e => { c.setPointerCapture(e.pointerId); points.set(e.pointerId, where(e)); moved = points.size > 1 ? 99 : 0; tip(null); };
  c.onpointermove = e => { const q = where(e), o = points.get(e.pointerId); if (o) { const a = q[0] - o[0], b = q[1] - o[1]; if (points.size > 1) { const z = [...points].find(p => p[0] !== e.pointerId)[1], k = Math.hypot(q[0] - z[0], q[1] - z[1]) / (Math.hypot(o[0] - z[0], o[1] - z[1]) || 1); v.zoom(k, (q[0] + z[0]) / 2, (q[1] + z[1]) / 2); } else { moved += Math.abs(a) + Math.abs(b); if (moved > 4) v.drag(a, b); } points.set(e.pointerId, q); dirty = true; } else { const h = v.pick(...q); tip(h, ...q); c.style.cursor = h ? 'pointer' : ''; if (!same(h, hover)) { hover = h; dirty = true; } } };
  c.onpointerup = e => { points.delete(e.pointerId); if (moved <= 4) { choose(v.pick(...where(e))); if (narrow.matches && sel) $('side').scrollIntoView({ block: 'start', behavior: calm ? 'auto' : 'smooth' }); } }; c.onpointercancel = e => points.delete(e.pointerId); c.onpointerleave = () => { tip(null); if (hover) { hover = null; dirty = true; } };
  c.addEventListener('wheel', e => { e.preventDefault(); v.zoom(Math.exp(-e.deltaY * (e.deltaMode ? .03 : .0014)), ...where(e)); dirty = true; }, { passive: false });
  c.ondblclick = () => { v.fit(); dirty = true; };
  c.onkeydown = e => { const a = { ArrowLeft: [-1, 0], ArrowRight: [1, 0], ArrowUp: [0, -1], ArrowDown: [0, 1] }[e.key]; if (a) v.turn(...a); else if (e.key === '+' || e.key === '=') v.zoom(1.25); else if (e.key === '-') v.zoom(.8); else if (e.key === '0') v.fit(); else return; e.preventDefault(); dirty = true; }; }
$('cam').onclick = e => { const k = e.target.closest('[data-cam]')?.dataset.cam; if (k === 'in') now().zoom(1.3); if (k === 'out') now().zoom(.77); if (k === 'fit') now().fit(); if (k === 'png') save(); dirty = true; };
function save() { now().draw(); const c = now().c, o = document.createElement('canvas'), x = o.getContext('2d'), d = c.width / c.clientWidth; o.width = c.width; o.height = c.height; x.fillStyle = '#070c14'; x.fillRect(0, 0, o.width, o.height); x.drawImage(c, 0, 0); x.scale(d, d); x.font = "500 13px 'JetBrains Mono',monospace"; x.textBaseline = 'top'; x.fillStyle = '#dbe8f5';
  for (const s of $('names').children) { const m = /translate\(([-\d.]+)px, ?([-\d.]+)px\)/.exec(s.style.transform); x.globalAlpha = s.className === 'off' ? .22 : 1; if (m && s.style.visibility !== 'hidden') x.fillText(s.textContent, +m[1], +m[2]); } x.globalAlpha = 1; x.font = '600 15px system-ui,sans-serif'; x.fillText(`Código de ${D.project}, dibujado con yiz-ai`, 18, 16);
  o.toBlob(b => { const a = document.createElement('a'); a.href = URL.createObjectURL(b); a.download = `codigo-${view === 'star' ? 'mapa' : 'arbol'}.png`; a.click(); setTimeout(() => URL.revokeObjectURL(a.href), 1000); }); }
const KEY = { star: `<span><i style="background:${STEEL[0]}"></i>Arco: una parte</span> <span><i style="background:#8198b0"></i>Rayo: una función</span> <span><i style="background:${GOLD}"></i>Función de ${LONG} líneas o más</span><br>Cada curva une un archivo con otro que usa.`, tree: `<span><i style="background:${STEEL[0]}"></i>Punto: una función</span> <span><i style="background:${GOLD}"></i>${LONG} líneas o más</span><br>El tronco es lo que más usan las demás partes. Más arriba, más cosas necesita.` };
function show(v) { view = v; $('star').hidden = v !== 'star'; $('tree').hidden = v !== 'tree'; document.querySelectorAll('[data-view]').forEach(b => b.setAttribute('aria-pressed', b.dataset.view === v)); $('names').replaceChildren(); $('key').innerHTML = KEY[v]; hover = null; tip(null); dirty = true; }
document.querySelector('.views').onclick = e => { const v = e.target.closest('[data-view]')?.dataset.view; if (v) { show(v); history.replaceState(null, '', v === 'tree' ? '#arbol' : '#'); } };
new ResizeObserver(() => { dirty = true; }).observe($('stage')); document.fonts?.ready.then(() => { dirty = true; });
let last = 0; const loop = t => { const s = Math.min(.05, (t - last) / 1000); last = t; if (view === 'tree') tree.step(s); if (dirty) { dirty = false; now().draw(); } requestAnimationFrame(loop); };
side(); show(location.hash === '#arbol' ? 'tree' : 'star'); requestAnimationFrame(loop); window.__code = { choose, tree, star, D };
})();
