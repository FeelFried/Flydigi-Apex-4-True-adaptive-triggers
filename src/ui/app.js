(() => {
'use strict';
const tr = Lang.tr;
const $ = s => document.querySelector(s), clone = o => JSON.parse(JSON.stringify(o)), wait = ms => new Promise(r => setTimeout(r, ms));
function h(tag, props, ...kids) {
  const svg = /^(svg|path|circle|rect|line|text|g)$/.test(tag), e = svg ? document.createElementNS('http://www.w3.org/2000/svg', tag) : document.createElement(tag);
  for (const [k, v] of Object.entries(props || {})) {
    if (v === undefined || v === null || v === false) continue;
    if (k.startsWith('on')) e.addEventListener(k.slice(2), v);
    else if (k === 'value' || k === 'checked' || k === 'disabled' || k === 'open') e[k] = v;
    else e.setAttribute(k, v === true ? '' : k === 'title' || k === 'aria-label' || k === 'placeholder' ? tr(v) : v);
  }
  for (const c of kids.flat(9)) if (c !== null && c !== undefined && c !== false) e.append(c.nodeType ? c : tr(String(c)));
  if (tag === 'select') e.value = String(props.value);
  return e;
}
const btn = (t, f, c = '', p = {}) => h('button', { class: 'btn ' + c, type: 'button', onclick: f, ...p }, t);
const seg = (val, opts, f, label) => h('div', { class: 'seg', role: 'group', 'aria-label': label }, opts.map(([v, t]) => h('button', { type: 'button', class: v === val ? 'on' : '', 'aria-pressed': String(v === val), onclick: () => v !== val && f(v) }, t)));
const pick = (val, opts, f, label) => h('select', { value: val, 'aria-label': label, onchange: e => f(+e.target.value) }, opts.some(o => o[0] === val) ? null : h('option', { value: String(val) }, 'Другое (' + val + ')'), opts.map(([v, t]) => h('option', { value: String(v) }, t)));
const check = (val, t, f, hint, dis) => h('label', { class: 'chk' }, h('input', { type: 'checkbox', checked: !!val, disabled: dis, onchange: e => f(e.target.checked) }), h('span', {}, t, hint && h('span', { class: 'mut small', style: 'display:block' }, hint)));
const field = (t, ...c) => h('label', { class: 'f' }, h('span', {}, t), ...c);
const small = (...t) => h('p', { class: 'mut small', style: 'margin:0' }, ...t);
// f получает значение при движении, done срабатывает, когда ползунок отпустили.
function slider(t, val, min, max, f, { cls = '', hint, show = v => v, done } = {}) {
  const o = h('output', {}, show(val));
  return h('label', { class: 'f ' + cls }, h('span', {}, t, o), h('input', { type: 'range', min, max, step: 1, value: val, oninput: e => { f(+e.target.value); o.textContent = show(+e.target.value); }, onchange: () => done && done() }), hint && h('span', { class: 'small' }, hint));
}
const num = (val, min, max, f, label) => h('input', { type: 'number', min, max, value: val, 'aria-label': label, onchange: e => { const v = Codec.lim(e.target.value, min, max); e.target.value = v; f(v); } });
const pct = v => v + ' %', of255 = v => Math.round(v / 2.55) + ' %', of127 = v => Math.round(v / 1.27) + ' %';
function toast(t, bad) { const b = $('#toast') || document.body.appendChild(h('div', { id: 'toast', role: 'status', 'aria-live': 'polite' })); const e = h('div', { class: bad ? 'bad' : '' }, t); b.append(e); setTimeout(() => e.remove(), bad ? 9000 : 3500); }
function ask(title, text, yes, danger, no = 'Отмена') {
  return new Promise(r => { const d = h('dialog', {}, h('h2', {}, title), h('p', {}, text), h('div', { class: 'row', style: 'justify-content:flex-end' }, btn(no, () => d.close('')), btn(yes, () => d.close('1'), danger ? 'bad' : 'main'))); d.addEventListener('close', () => { r(d.returnValue === '1'); d.remove(); }); document.body.append(d); d.showModal(); });
}

// ---------- Связь с программой ----------
const jobs = {}; let jobId = 0;
window.__job = (id, err, res) => { const j = jobs[id]; delete jobs[id]; if (j) err ? j[1](new Error(err)) : j[0](res); };
const job = (op, x = {}) => new Promise((ok, no) => { const id = ++jobId; jobs[id] = [ok, no]; Promise.resolve(nJob(id, op, x)).catch(no); });

const S = { page: 'adapt', st: {}, busy: '', names: ['', '', '', ''], btn: 4, mac: 0, set: null, conn: 0, lib: {} };
let C = null;                 // настройки программы
let cur = null, orig = null;  // cur: { slot, cfg, led } правим; orig: то, что в геймпаде
const open = s => ({ slot: s.slot, cfg: Codec.unhex(s.cfg), led: Codec.unhex(s.led) });
// Профиль доступен и в режиме Xbox: программа сама ненадолго переведёт геймпад в DInput.
const ready = () => !!(S.st.pad || S.st.xbox || S.st.moving);
const dirty = () => cur ? [Codec.hex(cur.cfg) !== orig.cfg && 'настройки', Codec.hex(cur.led) !== orig.led && 'подсветка'].filter(Boolean) : [];
const locked = () => cur && !Codec.known(cur.cfg);
const edit = f => { f(cur.cfg, cur.led); draw(); };
const touch = () => { const b = $('.bar'), n = bar(); if (b) b.replaceWith(n || ''); else if (n) $('main').append(n); };
let timer;
function save(redraw) { clearTimeout(timer); timer = setTimeout(() => nSet(C).catch(e => toast('Настройки не сохранились: ' + (e.message || e), true)), 120); if (redraw) draw(); }

async function work(text, f) {
  if (S.busy) return false; S.busy = text; draw();
  try { await f(); return true; } catch (e) { toast(e.message || String(e), true); return false; } finally { S.busy = ''; draw(); }
}
function take(s) { orig = s; cur = open(s); S.names[s.slot] = Codec.known(cur.cfg) ? Codec.name(cur.cfg) : ''; if (s.set) S.set = s.set; if (s.active >= 0) S.active = s.active; }
const load = (slot = -1, t = 'Читаю профиль…') => work(t, async () => take(await job('read', { slot })));
async function goSlot(n) {
  if (cur && n === cur.slot) return;
  if (dirty().length && !await ask('Отказаться от правок?', 'В профиле ' + (cur.slot + 1) + ' есть незаписанные изменения. Они пропадут.', 'Отказаться', true)) return;
  await work('Переключаю профиль…', async () => {
    try { await job('activate', { slot: n }); S.active = n; } catch (e) { toast(e.message + ' Профиль всё равно открыт для правки.', true); }
    take(await job('read', { slot: n }));
  });
}
async function commit() {
  if (!dirty().length) return;
  await work('Записываю и проверяю…', async () => {
    const c = cur.cfg.slice(); if (Codec.hex(c) !== orig.cfg) Codec.bump(c);
    const r = await job('write', { slot: cur.slot, cfg: Codec.hex(c), led: Codec.hex(cur.led), was: orig, name: S.names[cur.slot] }); take(r);
    toast('Записано и проверено' + (r.warn ? '. ' + r.warn : ''));
  });
}
const revert = () => { cur = open(orig); draw(); };
const snapshot = () => JSON.stringify({ type: 'apex4-profile', v: 1, time: new Date().toISOString(), slot: cur.slot, name: Codec.name(cur.cfg), cfg: Codec.hex(cur.cfg), led: Codec.hex(cur.led) });
function openFile(text) {
  if (!cur || locked()) throw new Error('Сначала подключите геймпад и дождитесь чтения профиля.');
  let o; try { o = JSON.parse(text.replace(/^\uFEFF/, '')); } catch { throw new Error('Файл не читается. Нужен профиль Apex 4 Studio или .fdg из Space Station.'); }
  const c = cur.cfg.slice(), l = cur.led.slice();
  if (o.type === 'apex4-profile') {
    const a = Codec.unhex(o.cfg), b = Codec.unhex(o.led); if (!Codec.known(a) || b.length !== 500) throw new Error('Файл профиля повреждён');
    const n = Math.min(a.length, c.length); c.set(a.slice(3, n), 3); l.set(b);
  } else Codec.fromFdg(Array.isArray(o) ? o[0] : o, c, l);
  cur.cfg = c; cur.led = l; draw(); toast('Профиль открыт. Чтобы он попал в геймпад, нажмите «Записать».');
}

// ---------- Каркас ----------
const PAGES = [['adapt', 'Адаптивные триггеры'], ['soft', 'Клавиатура и мышь'], 0, ['map', 'Кнопки'], ['macro', 'Макросы'], ['stick', 'Стики'], ['trig', 'Курки в профиле'], ['vib', 'Вибрация'], ['gyro', 'Гироскоп'], ['light', 'Подсветка'], 0, ['lib', 'Профили и копии'], ['dev', 'Геймпад'], ['test', 'Проверка'], ['app', 'Программа']];
const FREE = new Set(['adapt', 'soft', 'app', 'test']);
function bar() {
  if (S.busy) return h('div', { class: 'bar', role: 'status' }, h('div', { style: 'flex:1' }, S.busy, h('progress', {})));
  const d = dirty(); if (!d.length) return null;
  return h('div', { class: 'bar' }, h('div', {}, 'Не записано в профиль ' + (cur.slot + 1) + ': ' + d.join(', ')), h('div', { class: 'row' }, btn('Отменить правки', revert, 'ghost'), btn('Записать в геймпад', commit, 'main', { disabled: !ready() || locked() })));
}
const linkText = () => { const s = S.st; return s.pad ? [s.pad + ', прошивка ' + s.info.fw, s.info.wired ? 'По кабелю' : 'Через приёмник'] : s.moving ? [s.moving] : s.xbox ? ['Режим Xbox'] : ['Не подключён']; };
function draw() {
  const top = $('main')?.scrollTop || 0, same = S.drawn === S.page, f = document.activeElement?.dataset?.k; S.drawn = S.page;
  $('#app').replaceChildren(h('aside', {},
    h('div', { class: 'pad' }, h('div', { class: 'brand' }, h('b', {}, 'Apex 4 Studio'), h('div', { class: 'lang', role: 'group', 'aria-label': 'Язык интерфейса' }, [['ru', 'RU'], ['en', 'EN']].map(([l, t]) => h('button', { type: 'button', class: Lang.get() === l ? 'on' : '', 'aria-pressed': String(Lang.get() === l), onclick: () => { if (Lang.get() === l) return; C.lang = l; Lang.set(l); save(true); } }, t)))), h('div', { id: 'side' }, linkText().map(t => h('span', {}, t)))),
    h('div', { class: 'slots', role: 'group', 'aria-label': 'Профили в геймпаде' }, [0, 1, 2, 3].map(i => h('button', { type: 'button', class: cur?.slot === i ? 'on' : '', 'aria-pressed': String(cur?.slot === i), disabled: !ready() || !!S.busy, onclick: () => goSlot(i) }, h('i', {}, i + 1), h('span', {}, S.names[i] || 'Профиль ' + (i + 1))))),
    h('nav', { class: 'nav' }, PAGES.map(p => p ? h('button', { type: 'button', class: p[0] === S.page ? 'on' : '', 'aria-current': p[0] === S.page ? 'page' : null, onclick: () => { S.page = p[0]; S.capture = null; S.lib.ready = false; S.fly = undefined; draw(); } }, p[1]) : h('hr')))),
    h('main', {}, body(), bar()));
  if (same) $('main').scrollTop = top;
  if (f) document.querySelector(`[data-k="${f}"]`)?.focus();
  live();
}
function body() {
  if (!C) return h('div', { class: 'empty' }, 'Загружаю…');
  if (!FREE.has(S.page) && !cur) return h('div', { class: 'empty' }, S.st.pad || S.busy ? [h('h1', {}, S.busy ? 'Читаю настройки' : 'Настройки ещё не прочитаны'), !S.busy && btn('Прочитать', () => load(), 'main')] : needPad());
  return h('div', { class: 'page' }, !FREE.has(S.page) && !S.st.pad && h('div', { class: 'note' }, ready() ? 'Геймпад в режиме Xbox. Чтобы записать профиль, программа сама ненадолго переведёт его в DInput и вернёт обратно. Игра на несколько секунд потеряет геймпад.' : 'Геймпад не подключён. Правки останутся здесь, записать их можно после подключения.'),
    !FREE.has(S.page) && locked() && h('div', { class: 'note bad' }, 'Этот формат профиля программа не знает. Запись отключена, чтобы ничего не испортить.'), VIEW[S.page]());
}
const toD = async () => { await nMode('d'); toast('Перевожу геймпад в DInput. Это занимает несколько секунд.'); };
const REPLUG = 'Драйвер загрузился позже, чем подключился геймпад. Выключите и включите геймпад, а если он на кабеле, вставьте кабель заново.';
const needPad = () => S.st.moving ? [h('h1', {}, S.st.moving)] : S.st.xbox ? [h('h1', {}, 'Геймпад в режиме Xbox'), S.st.replug && h('div', { class: 'note' }, REPLUG), h('p', {}, 'Чтобы прочитать или записать профиль, программа сама ненадолго переведёт геймпад в DInput и вернёт обратно. Игра на несколько секунд потеряет геймпад.'), btn('Прочитать настройки', () => load(), 'main'), btn('Перевести в DInput и оставить', toD, 'ghost'), small('Второй вариант удобнее для долгой настройки: записи пойдут сразу, без переключений.')]
  : [h('h1', {}, 'Геймпад не найден'), h('p', {}, S.st.padErr || ''), h('p', {}, 'Включите Apex 4 и подключите его кабелем или через приёмник.')];
const head = (t, s) => [h('h1', {}, t), h('p', { class: 'mut' }, s)];
const card = (t, ...c) => h('section', { class: 'card stack' }, t && h('h2', { style: 'margin:0' }, t), ...c);

// ---------- Общие списки ----------
const PADKEYS = [[4, 'A'], [5, 'B'], [7, 'X'], [8, 'Y'], [10, 'LB'], [11, 'RB'], [12, 'LT'], [13, 'RT'], [14, 'L3 (левый стик)'], [15, 'R3 (правый стик)'], [0, 'Вверх'], [2, 'Вниз'], [3, 'Влево'], [1, 'Вправо'], [6, 'Select'], [9, 'Start']];
const BACK = [[18, 'M1'], [19, 'M2'], [20, 'M3'], [21, 'M4']], ALL = [...PADKEYS, ...BACK], keyName = i => ALL.find(k => k[0] === i)?.[1] || 'Кнопка ' + i;
const SPOT = { 10: [118, 62, 52, 18, 'LB'], 11: [402, 62, 52, 18, 'RB'], 12: [118, 30, 40, 18, 'LT'], 13: [402, 30, 40, 18, 'RT'], 14: [150, 138, 30, 0, 'L3'], 15: [316, 206, 30, 0, 'R3'], 8: [388, 106, 15, 0, 'Y'], 7: [358, 136, 15, 0, 'X'], 5: [418, 136, 15, 0, 'B'], 4: [388, 166, 15, 0, 'A'], 0: [204, 182, 14, 0, '↑'], 2: [204, 230, 14, 0, '↓'], 3: [180, 206, 14, 0, '←'], 1: [228, 206, 14, 0, '→'], 6: [214, 112, 13, 0, '⧉'], 9: [306, 112, 13, 0, '☰'], 19: [196, 352, 30, 16, 'M2'], 21: [128, 372, 30, 16, 'M4'], 18: [324, 352, 30, 16, 'M1'], 20: [392, 372, 30, 16, 'M3'] };
function padView(active, mapped, onclick) {
  return h('svg', { class: 'padsvg', viewBox: '0 0 520 408' }, h('path', { class: 'body', d: 'M120 78C80 80 62 108 52 154L34 246C28 286 44 306 68 300 98 292 112 256 146 250L374 250C408 256 422 292 452 300 476 306 492 286 486 246L468 154C458 108 440 80 400 78Z' }), h('text', { class: 'cap', x: 260, y: 330 }, 'Кнопки на обороте'),
    Object.entries(SPOT).map(([k, [x, y, w, r, t]]) => h('g', { class: ['b', mapped(+k) && 'map', +k === active && 'on'].filter(Boolean).join(' '), 'data-b': k, tabindex: onclick ? 0 : null, role: onclick ? 'button' : null, 'aria-label': keyName(+k), onclick: onclick && (() => onclick(+k)), onkeydown: onclick && (e => { if (e.key === 'Enter' || e.key === ' ') { e.preventDefault(); onclick(+k); } }) },
      r ? h('rect', { x: x - w, y: y - r / 2 - 4, width: w * 2, height: r + 8, rx: 7 }) : h('circle', { cx: x, cy: y, r: w }), h('text', { x, y: y + 1 }, t))));
}
const SIDES = ['Левый курок', 'Правый курок'];
const MODES = [[0, 'Обычный'], [1, 'Гонка'], [2, 'Отдача'], [3, 'Снайпер'], [4, 'Упор']];
const ABOUT = ['Курок ходит свободно.', 'Ровное сопротивление с выбранного места хода, как педаль.', 'Курок дрожит, пока нажат дальше выбранного места.', 'Сопротивление на участке хода, потом провал, как спуск винтовки.', 'Ход заканчивается раньше: дальше курок не идёт.'];
// [номер параметра, подпись, от, до]; последний у отдачи и снайпера — флажок.
const PAR = [[], [[0, 'Где начинается', 0, 192], [1, 'Сопротивление', 1, 255]], [[0, 'Где начинается', 0, 192], [1, 'Постоянное сопротивление', 1, 255], [2, 'Сила дрожи', 1, 255], [3, 'Частота', 1, 255]], [[0, 'Где начинается', 0, 192], [1, 'Длина участка', 1, 255], [2, 'Сопротивление', 1, 255]], [[0, 'Где останавливается', 20, 200]]];
function effect(e, done, live, flag) {
  return [seg(e.mode, MODES, m => { e.mode = m; e.p = Codec.FRESH[m].slice(); if (m === 1 && !e.p[1]) e.p[1] = 30; done(true); }, 'Режим курка'), small(ABOUT[e.mode] || ''),
    (PAR[e.mode] || []).map(([i, t, a, b]) => slider(t, e.p[i], a, b, v => { e.p[i] = v; live && live(); }, { done: () => done(false) })),
    flag && (e.mode === 2 || e.mode === 3) && check(e.p[4], 'Игра видит нажатие только с места, где начинается эффект', v => { e.p[4] = +v; done(false); })];
}
const limits = () => { if (!cur || locked()) return null; const m = Codec.motor(cur.cfg); return !m.on || Math.max(...m.min) > 0 || Math.min(...m.max) < 255 || m.scale < 100 ? m : null; };
async function fixLimits() {
  edit(b => { Codec.setMotor(b, { on: true, min: [0, 0], max: [255, 255], scale: 100 }); });
  await commit();
}

// ---------- Страницы ----------
const HAPS = [['hl', 'Звук, левый мотор'], ['hr', 'Звук, правый мотор']];
const BARS = [['l', 'Игра, левый мотор', 255], ['r', 'Игра, правый мотор', 255], ['tl', 'Левый курок', 255], ['tr', 'Правый курок', 255]];
let run = 0;
const tryIt = (l, r, ms = 1500) => { run++; nTry(l, r, ms); };
async function wave() { const id = ++run, t0 = performance.now(); while (id === run && performance.now() - t0 < 9000) { const v = Math.round(127.5 - 127.5 * Math.cos((performance.now() - t0) / 3000 * 2 * Math.PI)); nTry(v, v, 200); await wait(20); } if (id === run) nTry(0, 0, 0); }
async function hits() { const id = ++run; for (const [a, b, n] of [[250, 250, 6], [120, 120, 10], [60, 90, 14]]) for (let i = 0; i < n; i++) { if (id !== run) return; nTry(255, 255, a); await wait(a + b); } }
const cfgSlider = (k, t, a, b, o = {}) => slider(t, C[k], a, b, v => { C[k] = v; if (k === 'min' && C.max < v) C.max = v; if (k === 'max' && C.min > v) C.min = v; if (k === 'hapMin' && C.hapMax < v) C.hapMax = v; if (k === 'hapMax' && C.hapMin > v) C.hapMin = v; if (k === 'freqLow' && C.freqHigh < v) C.freqHigh = v; if (k === 'freqHigh' && C.freqLow > v) C.freqLow = v; save(); }, { ...o, done: draw });
const SRC = [[0, 'Сильнейший мотор'], [1, 'Левый мотор'], [2, 'Правый мотор']];

function mixCard(i) {
  const m = C.mix[i], k = i ? 'R' : 'L', done = r => save(true);
  return h('section', { class: 'card stack ' + k }, h('h2', { style: 'margin:0' }, SIDES[i]),
    h('div', { class: 'stack' }, h('b', {}, 'Без вибрации'), effect(m.quiet, done, save)),
    h('div', { class: 'layer' }, h('b', {}, 'Когда игра вибрирует'),
      seg(m.answer, [[0, 'Дрожь'], [1, 'Сопротивление'], [2, 'Не отвечать']], v => { m.answer = v; save(true); }, 'Ответ на вибрацию'),
      m.answer < 2 && [field('Что повторяет', pick(C['src' + k], SRC, v => { C['src' + k] = v; save(); }, 'Источник вибрации')), slider('Коэффициент силы', C['coef' + k], 0, 300, v => { C['coef' + k] = v; save(); }, { show: pct }),
        (m.quiet.mode === 1 || m.quiet.mode === 2) && check(m.keep, 'Оставлять сопротивление и под вибрацией', v => { m.keep = v; save(); })]),
    h('div', { class: 'layer' }, h('b', {}, 'Сильный удар'), check(m.strongAt > 0, 'Переключать курок на другой эффект', v => { m.strongAt = v ? 220 : 0; if (v && !m.strong.mode) m.strong = { mode: 4, p: Codec.FRESH[4].slice() }; save(true); }, 'Например, упор на время взрыва или столкновения'),
      m.strongAt > 0 && [slider('С какой вибрации', m.strongAt, 20, 255, v => { m.strongAt = v; save(); }, { show: of255 }), slider('Сколько держать после удара', m.strongMs, 50, 2000, v => { m.strongMs = v; save(); }, { show: v => v + ' мс' }), effect(m.strong, done, save)]));
}

// Режим DualSense: пробные эффекты в том виде, в каком их шлют игры
const zoned = (type, f, hz = 0) => { let m = 0, p = 0n; for (let z = 0; z < 10; z++) { const v = f(z); if (v) { m |= 1 << z; p |= BigInt(v - 1) << BigInt(3 * z); } } const n = Number(p); return [type, m & 255, m >> 8, n & 255, n >>> 8 & 255, n >>> 16 & 255, n >>> 24, 0, 0, hz, 0]; };
const DSFX = [['Снять', [5]], ['Сопротивление', zoned(0x21, z => z > 1 ? 5 : 0)], ['Всё туже', zoned(0x21, z => z > 1 ? z - 1 : 0)], ['Спуск', [0x25, 0x24, 0, 7]], ['Автомат', zoned(0x26, z => z > 3 ? 8 : 0, 12)], ['Мелкая дрожь', zoned(0x26, z => z > 1 ? 4 : 0, 60)]];

async function lightTest() {
  const names = ['', 'красным', 'зелёным', 'синим', 'голубым', 'голубым']; let found = 0, info = null;
  // Прямая команда цвета (способы 4 и 5) на Apex 4 пользователя ламп не меняет, поэтому её не пробуем.
  for (const way of [1, 3]) {
    let g; if (!await work('Меняю цвет ламп…', async () => { g = await job('light', { slot: way }); })) break;
    if (!g.ok) continue;
    if (await ask('Лампы на геймпаде горят ' + names[way] + '?', 'Если цвет другой, попробую следующий способ.', 'Да', false, 'Нет')) { found = way; info = g; break; }
  }
  await job('light', { slot: 0 }).catch(() => {});
  if (found && Math.max(info.gap, info.deaf) > 300 && !await ask('Оставить?', `При каждой смене цвета геймпад примерно ${(Math.max(info.gap, info.deaf) / 1000).toFixed(1)} с не принимает команды: вибрация и эффекты курков в это время пропадают.`, 'Оставить')) found = 0;
  C.glow = found; C.glowMs = found ? Math.min(info.deaf, 8000) : 0; save(true); toast(found ? 'Подсветкой управляет игра' : 'Подсветка осталась как в профиле', !found);
}

// Кнопку с кружком программа узнаёт по нажатию: её места в отчёте заранее не знаем.
async function touchFind() {
  await work('Нажмите и отпустите кнопку с кружком на геймпаде. Жду 10 секунд…', async () => { C.dsTouch = await job('key'); save(true); toast('Кружок теперь нажимает тачпад'); }) || draw();
}

// Скорость мигания геймпад задаёт в своих единицах. Сколько это в секундах, измеряем по нажатиям человека.
function tapRed(title) {
  return new Promise(r => {
    const at = [], d = h('dialog', {}, h('h2', {}, title), h('p', {}, 'Геймпад мигает красным и синим. Нажимайте кнопку каждый раз, когда лампы становятся красными.'),
      btn('Красный!', () => { at.push(performance.now()); d.querySelector('#tapn').textContent = tr('Осталось нажатий: ' + (6 - at.length)); if (at.length === 6) d.close('1'); }, 'main'), h('p', { id: 'tapn', class: 'mut small' }, 'Осталось нажатий: 6'),
      h('div', { class: 'row', style: 'justify-content:flex-end' }, btn('Не мигает', () => d.close('no'), 'ghost'), btn('Отмена', () => d.close(''), 'ghost')));
    d.addEventListener('close', () => { const v = d.returnValue; d.remove(); r(v === '1' ? Math.round((at[5] - at[0]) / 5) : v === 'no' ? 0 : -1); });
    document.body.append(d); d.showModal();
  });
}
async function loopTest() {
  const ms = [];
  for (const [t, title] of [[1, 'Быстрое мигание, 1 из 2'], [3, 'Медленное мигание, 2 из 2']]) {
    if (!await work('Готовлю мигание. Это займёт до 15 секунд…', () => job('blink', { slot: t }))) break;
    const v = await tapRed(title); if (v <= 0) { if (!v) toast('Мигание не подошло, оставляю как было', true); break; }
    ms.push(v);
  }
  await job('blink', { slot: 0 }).catch(() => {});
  if (ms.length < 2) return;
  const [fast, slow] = ms; if (fast < 50 || slow < fast * 1.3) return toast(`Не получилось: медленное ${slow} мс, быстрое ${fast} мс. Попробуйте ещё раз.`, true);
  C.loop1 = fast; C.loop3 = slow; save(true); toast('Готово. Мигалки из игры теперь показывает сам геймпад');
}

function dsCards() {
  const s = S.st, inst = () => work('Устанавливаю драйвер…', async () => { await nDS(); for (let i = 0; i < 60; i++) { await wait(500); if ((await nState()).ds) { toast('Драйвер установлен, виртуальный DualSense подключён'); return; } } throw new Error('Виртуальный DualSense не появился. Сохраните журнал на странице «Программа».'); });
  return [s.virtErr && !s.ds && S.st.pad && h('div', { class: 'note' }, h('p', {}, 'Виртуальный DualSense создаёт драйвер из Space Station, а Windows его сейчас не видит. Его можно поставить из папки Space Station, служба для этого не нужна.'), btn('Установить драйвер', inst, 'sm', { disabled: !!S.busy })),
    h('div', { class: 'grid two' },
      card('Курки', cfgSlider('dsForce', 'Сила сопротивления', 0, 200, { show: pct, hint: 'Насколько туго отвечают эффекты «сопротивление» и «спуск»' }), cfgSlider('dsShake', 'Сила дрожи', 0, 200, { show: pct, hint: 'Для автомата, пулемёта и других дрожащих эффектов' }), cfgSlider('rate', 'Команд в секунду на курок', 0, 40, { show: v => v || 'авто' })),
      card('Проба эффекта', h('div', { class: 'row' }, DSFX.map(([t, f]) => btn(t, () => nTryDS(f), 'sm'))), small('Эффект встаёт на оба курка и держится, пока вы его не снимете или игра не пришлёт свой.'))),
    card('Вибрация из звука', check(C.dsSound, 'Превращать звуковую вибрацию DualSense в обычную', v => { C.dsSound = v; save(true); }, 'Многие игры шлют вибрацию не командами моторам, а звуком. Программа слушает его и крутит моторы. Этот же режим нужен для гироскопа'),
      C.dsSound && s.noUSB && h('div', { class: 'note' }, h('p', {}, /usbip-win2$/.test(s.noUSB) ? 'Для этого нужен драйвер usbip-win2, а его нет. Его ставит Install-Drivers из APEXtoDS, или возьмите установщик на github.com/vadimgrn/usbip-win2. Пока работает DualSense без звука, и гироскоп в играх может молчать.' : 'Полный DualSense не подключился: ' + s.noUSB + '. Пока работает DualSense без звука, и гироскоп в играх может молчать.')),
      C.dsSound && [h('div', { class: 'row' }, [['Лёгкое касание', 0], ['Щелчки', 1], ['Гул', 2], ['Нарастание', 3]].map(([t, n]) => btn(t, () => nFeel(n), 'sm')), small('Проба без игры.')),
        h('div', { class: 'grid two' }, h('div', { class: 'stack' }, cfgSlider('hapMin', 'Самая слабая вибрация', 1, 100, { show: pct, hint: 'С этой силы моторы начинают' }), cfgSlider('hapMax', 'Самая сильная вибрация', 1, 100, { show: pct }), cfgSlider('hapGain', 'Чувствительность', 10, 500, { show: pct, hint: 'Поднимите, если игра вибрирует слишком слабо' })),
          h('div', { class: 'stack' }, cfgSlider('hapKick', 'Подчёркивать начало удара', 0, 100, { show: pct, hint: 'Помогает моторам раскрутиться на коротких щелчках' }), cfgSlider('hapGate', 'Не замечать тише', 0, 50, { show: pct }), field('Как делить между моторами', seg(C.hapSplit, [[false, 'По сторонам'], [true, 'По высоте звука']], v => { C.hapSplit = v; save(true); }, 'Деление вибрации')), small(C.hapSplit ? 'Низкий гул идёт в левый мотор, мелкая дрожь в правый.' : 'Левая сторона игры идёт в левый мотор, правая в правый.')))]),
    h('div', { class: 'grid two' }, card(C.dsSound ? 'Обычная вибрация' : 'Основные моторы', cfgSlider('grip', 'Сила', 0, 200, { show: pct }), cfgSlider('gripMin', 'Подъём слабой вибрации', 0, 200)),
      card('Нажатие тачпада', field('Чем нажимать', pick(C.dsTouch > 5 ? 6 : C.dsTouch, [[6, 'Кнопка с кружком рядом с Home'], [0, 'Ничем'], [1, 'M1'], [2, 'M2'], [3, 'M3'], [4, 'M4'], [5, 'Select (Create тогда не нажимается)']], v => { if (v === 6) return touchFind(); C.dsTouch = v; save(); }, 'Нажатие тачпада')), small('Для M1–M4 кнопка в профиле геймпада должна быть без назначения. Select становится Create, Start — Options, Home — PS. Кружок геймпад может использовать и сам, например для своего гироскопа.'))),
    card('Подсветка', check(C.glow > 0, 'Игра управляет подсветкой геймпада', v => { if (v) { draw(); lightTest(); } else { C.glow = 0; save(true); } }, [C.glow ? 'Когда режим выключится, вернётся подсветка из профиля' : 'При включении программа подберёт способ: покажет цвет и спросит, загорелся ли он', C.glow === 1 || C.glow === 3 ? (S.st.info?.ram && !S.st.info.wired ? h('span', {}, 'Через приёмник цвет меняется не чаще раза в две секунды: если чаще, геймпад на пару секунд перестаёт слушать вибрацию и курки. Мигалку и радугу лучше отдать геймпаду (кнопка «Настроить мигание» ниже).') : S.st.info?.wired ? h('span', {}, 'Геймпад на кабеле: цвет меняется почти без задержки, потому что запись занимает десятки миллисекунд и связь не рвётся. Мигалку и радугу лучше отдать геймпаду (кнопка «Настроить мигание» ниже): сам плавно переключать цвета он не умеет.') : h('span', { class: 'warn' }, 'На этой прошивке игра управляет подсветкой только по кабелю: через приёмник запись цвета рвёт связь. С прошивки 6.8.3.7 цвет меняется и через приёмник.')) : C.glow ? h('span', {}, 'Цвет меняется прямой командой, без записи в память геймпада: подвисаний быть не должно. Мигалки и радугу геймпад показывает так, как их присылает игра.') : null]),
      C.glow > 0 && [cfgSlider('lightMax', 'Яркость', 1, 100, { show: pct }), C.glow >= 4 && h('div', { class: 'row' }, h('span', { id: 'gcol', class: 'sw', style: 'display:inline-block' }), small('Цвет, который сейчас просит игра')), C.glow >= 4 && h('div', { class: 'row' }, btn('Подобрать способ заново', lightTest, 'sm', { disabled: !S.st.pad || !!S.busy })), C.glow < 4 && [h('div', { class: 'row' }, btn(C.loop1 ? 'Настроить мигание заново' : 'Настроить мигание', loopTest, 'sm', { disabled: !S.st.pad || !!S.busy }), C.loop1 > 0 && btn('Без мигания', () => { C.loop1 = C.loop3 = 0; save(true); }, 'sm ghost')), small(C.loop1 ? `Мигание настроено: круг ${(C.loop1 / 1000).toFixed(1)} с на быстрой скорости, ${(C.loop3 / 1000).toFixed(1)} с на медленной. Программа узнаёт мигалку или радугу за несколько секунд. Между разными цветами мигалки лампы на миг гаснут, чтобы цвета не смешивались.` : 'Геймпад сам покажет полицейскую мигалку или радугу, если один раз измерить его скорость. Это займёт минуту.'), h('div', { class: 'row' }, h('span', { id: 'gcol', class: 'sw', style: 'display:inline-block' }), small('Цвет, который сейчас просит игра'))]]),
    card('Что нужно в игре', small('Игра должна поддерживать DualSense на ПК по кабелю. Если запускаете через Steam, выключите для неё Steam Input, иначе Steam покажет ей Xbox. Движений пальцем по тачпаду нет, только нажатие.' + (C.dsSound ? ' Вместе с геймпадом в Windows появляется его звуковая карта. Если звук игры вдруг пропал, проверьте, что основным устройством остались ваши колонки или наушники.' : '')))];
}

// Клавиши Windows
const VK = [[8, 'Backspace'], [9, 'Tab'], [13, 'Enter'], [19, 'Pause'], [20, 'Caps Lock'], [27, 'Esc'], [32, 'Пробел'], [33, 'Page Up'], [34, 'Page Down'], [35, 'End'], [36, 'Home'], [37, '←'], [38, '↑'], [39, '→'], [40, '↓'], [44, 'Print Screen'], [45, 'Insert'], [46, 'Delete'], ...Array.from('0123456789', (c, i) => [48 + i, c]), ...Array.from('ABCDEFGHIJKLMNOPQRSTUVWXYZ', c => [c.charCodeAt(0), c]), ...Array.from({ length: 10 }, (_, i) => [96 + i, 'Num ' + i]), [106, 'Num *'], [107, 'Num +'], [109, 'Num −'], [110, 'Num .'], [111, 'Num /'], ...Array.from({ length: 12 }, (_, i) => [112 + i, 'F' + (i + 1)]), [186, ';'], [187, '='], [188, ','], [189, '−'], [190, '.'], [191, '/'], [192, '`'], [219, '['], [220, '\\'], [221, ']'], [222, "'"], [173, 'Без звука'], [174, 'Тише'], [175, 'Громче'], [176, 'Следующий трек'], [177, 'Предыдущий трек'], [179, 'Пауза и воспроизведение']];
const CODE = { Minus: 189, Equal: 187, BracketLeft: 219, BracketRight: 221, Semicolon: 186, Quote: 222, Backquote: 192, Backslash: 220, Comma: 188, Period: 190, Slash: 191, NumpadMultiply: 106, NumpadAdd: 107, NumpadSubtract: 109, NumpadDecimal: 110, NumpadDivide: 111, NumpadEnter: 13 };
const vkOf = e => CODE[e.code] || (/^Key([A-Z])$/.exec(e.code)?.[1].charCodeAt(0)) || (/^Digit(\d)$/.exec(e.code) ? 48 + +e.code[5] : 0) || (/^Numpad(\d)$/.exec(e.code) ? 96 + +e.code[6] : 0) || e.keyCode;
const MODS = [[1, 'Ctrl'], [2, 'Shift'], [4, 'Alt'], [8, 'Win']], MB = [[1, 'Левая кнопка мыши'], [2, 'Правая кнопка мыши'], [3, 'Средняя кнопка мыши'], [4, 'Мышь: назад'], [5, 'Мышь: вперёд'], [6, 'Колесо вверх'], [7, 'Колесо вниз']];
const softText = a => a.kind === 2 ? MB.find(m => m[0] === a.code)?.[1] : a.kind === 1 ? [...MODS.filter(m => a.mods & m[0]).map(m => m[1]), a.code ? VK.find(v => v[0] === a.code)?.[1] || 'Клавиша ' + a.code : ''].filter(Boolean).join(' + ') : '';
const isMod = k => ['Control', 'Shift', 'Alt', 'Meta'].includes(k), modsOf = e => (e.ctrlKey ? 1 : 0) | (e.shiftKey ? 2 : 0) | (e.altKey ? 4 : 0) | (e.metaKey ? 8 : 0);
addEventListener('keydown', e => { if (!S.capture) return; e.preventDefault(); e.stopPropagation(); if (isMod(e.key)) { S.mods = modsOf(e); return; } const f = S.capture; S.capture = null; f(vkOf(e), modsOf(e)); }, true);
addEventListener('keyup', e => { if (S.capture && isMod(e.key) && S.mods) { e.preventDefault(); const f = S.capture, m = S.mods; S.capture = null; S.mods = 0; f(0, m); } }, true);
const SOFTKEYS = [0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 18, 19, 20, 21], softIdx = k => SOFTKEYS.indexOf(k);

function curveBox(c, after) {
  const X = v => 28 + v / 127 * 260, Y = v => 272 - v / 127 * 260, L = v => Codec.lim(v, 0, 127); let el;
  const paint = () => { const d = `M${X(L(c.zero))} ${Y(0)}L${X(L(c.x0))} ${Y(L(c.y0))}L${X(L(c.x1))} ${Y(L(c.y1))}L${X(127)} ${Y(L(c.y1))}`;
    el.replaceChildren(...[1, 2, 3].flatMap(i => [h('line', { class: 'g', x1: X(i * 32), x2: X(i * 32), y1: Y(0), y2: Y(127) }), h('line', { class: 'g', y1: Y(i * 32), y2: Y(i * 32), x1: X(0), x2: X(127) })]), h('line', { class: 'd', x1: X(0), y1: Y(0), x2: X(127), y2: Y(127) }), h('path', { class: 'a', d: d + `L${X(127)} ${Y(0)}Z` }), h('path', { class: 'c', d }),
      ...[[c.x0, c.y0], [c.x1, c.y1]].map(q => h('circle', { cx: X(L(q[0])), cy: Y(L(q[1])), r: 7 })), h('text', { x: 158, y: 292, 'text-anchor': 'middle' }, 'Отклонение'), h('text', { x: -142, y: 16, transform: 'rotate(-90)', 'text-anchor': 'middle' }, 'Что видит игра')); };
  el = h('svg', { class: 'curve', viewBox: '0 0 300 300', role: 'img', 'aria-label': 'Кривая стика' });
  el.addEventListener('pointerdown', e => {
    const r = el.getBoundingClientRect(), at = v => [L(((v.clientX - r.left) / r.width * 300 - 28) / 260 * 127), L((272 - (v.clientY - r.top) / r.height * 300) / 260 * 127)], [x, y] = at(e);
    const i = Math.hypot(x - c.x0, y - c.y0) <= Math.hypot(x - c.x1, y - c.y1) ? 0 : 1; el.setPointerCapture(e.pointerId);
    const mv = v => { const [a, b] = at(v); if (i) { c.x1 = Math.max(a, c.x0); c.y1 = Math.max(b, c.y0); } else { c.x0 = Codec.lim(a, c.zero, L(c.x1)); c.y0 = Math.min(b, L(c.y1)); } c.type = 3; paint(); after(); };
    el.addEventListener('pointermove', mv); el.addEventListener('pointerup', () => { el.removeEventListener('pointermove', mv); draw(); }, { once: true });
  });
  paint(); return [el, paint];
}

function sensorCard() {
  const find = () => work('Ищу, как включить датчики. Покрутите геймпад…', async () => {
    const m = await job('sensors', {});
    if (!m) return toast('Датчики уже работают');
    C.sense = m; save(true); toast('Датчики работают. Программа будет сама включать их для DualSense.');
  });
  return card('Датчики движения', h('div', { class: 'note', id: 'asleep', hidden: true }, h('p', {}, 'Датчики молчат. Включите их командой, а если не поможет, нажмите на геймпаде кнопку с кружком рядом с Home.'), btn('Включить датчики', find, 'sm', { disabled: !S.st.pad || !!S.busy })),
    [['g0', 'Наклон'], ['g1', 'Поворот'], ['g2', 'Крен']].map(([k, t]) => h('div', { class: 'mt' }, h('span', {}, t), h('div', {}, h('i', { id: 'b_' + k })), h('output', { id: 'o_' + k }, '0'))), small(h('span', { id: 'acc' })), small('Покрутите геймпад: полоски показывают градусы в секунду.'),
    check(C.noMouse, 'Не двигать курсор гироскопом в режиме DualSense', v => { C.noMouse = v; save(); }, 'Если после кнопки с кружком бегает курсор. Проба: если датчики от этого уснут, выключите'),
    C.sense > 0 && check(true, 'Включать датчики командой', () => { C.sense = 0; save(true); }, 'Только на время режима DualSense и гироскопа как мыши'));
}

function flyCard() {
  const f = S.fly; if (!f) return null;
  const go = on => work(on ? 'Возвращаю службу Flydigi…' : 'Отключаю службу Flydigi…', async () => {
    await nFlySet(on);
    for (let i = 0; i < 60; i++) { await wait(500); S.fly = await nFly(); if (on ? S.fly.running : (!S.fly.found || S.fly.off && !S.fly.running) && S.fly.driver && S.fly.boot) { toast(on ? 'Служба Flydigi снова работает' : 'Служба отключена. Переподключите геймпад или перезагрузите компьютер.'); return; } }
    throw new Error('Изменение не подтвердилось. Посмотрите состояние ниже и попробуйте ещё раз.');
  });
  const rows = [['служба Flydigi', !f.found ? 'не установлена' : f.running ? 'работает' : f.off ? 'отключена' : 'остановлена'], ['драйвер', f.driver ? f.boot ? 'загружен, запускается с Windows' : 'загружен, запускает его служба' : 'не загружен']];
  return card('Служба Flydigi', rows.map(([a, b]) => h('div', { class: 'small' }, a[0].toUpperCase() + a.slice(1) + ': ' + b)), small('Программе нужны только драйверы из Space Station: один переводит геймпад в DInput, второй создаёт виртуальный DualSense. Саму службу можно отключить, чтобы она не занимала процессор. Space Station без неё не увидит геймпад, пока вы не вернёте службу.'),
    h('div', { class: 'row' }, (f.running || f.found && !f.off || !f.boot) && btn('Отключить службу, оставить драйвер', () => go(false), 'sm'), f.found && f.off && btn('Вернуть службу', () => go(true), 'sm'), small('Windows спросит разрешение администратора.')));
}

const VIEW = {
  adapt() {
    const m = limits(), slow = C.freqAuto ? Math.min(C.freqLow, C.freqHigh) < 100 : C.freq < 100;
    return [h('div', { class: 'row sp' }, h('div', {}, head('Адаптивные триггеры', (C.kind ? 'Игра видит DualSense и сама задаёт эффекты курков.' : 'Программа ловит вибрацию игры и управляет курками на ходу.') + ' Эти настройки хранятся в программе, в профиль геймпада они не пишутся.')), btn(C.on ? 'Включены' : 'Выключены', () => { C.on = !C.on; save(true); }, C.on ? 'main' : '', { 'aria-pressed': String(C.on), id: 'on' })),
      h('div', { class: 'stack', style: 'margin-bottom:16px' }, seg(C.kind, [[0, 'Xbox: эффекты по вибрации'], [1, 'DualSense: эффекты из игры']], v => { C.kind = v; save(true); }, 'Режим триггеров'), small('Переключайте до запуска игры: для неё это другой геймпад.')),
      m && h('div', { class: 'note' }, h('p', {}, 'Профиль ' + (cur.slot + 1) + ' сам ограничивает основную вибрацию: ', !m.on ? 'она выключена' : `сила ${m.scale} %, левый мотор ${m.min[0]}–${m.max[0]}, правый ${m.min[1]}–${m.max[1]}`, '. С программой лучше открыть полный диапазон, силу настроите здесь же.'), btn('Открыть полный диапазон в профиле', fixLimits, 'sm', { disabled: !S.st.pad || !!S.busy })),
      h('div', { class: 'stack' }, h('section', { class: 'card stack' }, h('div', { id: 'stat' }), h('div', { class: 'bars' }, [...BARS.slice(0, 2), ...(C.kind && C.dsSound ? HAPS : []), ...BARS.slice(2)].map(([k, t]) => h('div', { class: 'mt' }, h('span', { class: 'small' }, t), h('div', {}, h('i', { id: 'b_' + k })), h('output', { id: 'o_' + k }, '0')))), small(h('span', { id: 'rate' })),
        h('div', { class: 'row' }, [25, 50, 75, 100].map(p => btn(p + ' %', () => tryIt(Math.round(p * 2.55), Math.round(p * 2.55)), 'sm', { 'data-v': p })), btn('Гул', () => tryIt(200, 0), 'sm'), btn('Дрожь', () => tryIt(0, 200), 'sm'), btn('Волна', wave, 'sm'), btn('Удары', hits, 'sm'), small(C.kind ? 'Проба основных моторов без игры.' : 'Проба без игры. Держите курки нажатыми наполовину.'))),
        C.kind ? dsCards() : [h('div', { class: 'grid two' }, mixCard(0), mixCard(1)),
        h('div', { class: 'grid two' }, card('Характер дрожи', cfgSlider('threshold', 'Порог', 0, 200, { hint: 'Вибрацию слабее курки пропускают' }), cfgSlider('min', 'Самая слабая отдача', 1, 255), cfgSlider('max', 'Самая сильная отдача', 1, 255), cfgSlider('ramp', 'Мягкий вход', 0, 100, { show: pct, hint: 'На какой доле хода сила становится полной. 0 включает её сразу' }), cfgSlider('start', 'Добавочное сопротивление под вибрацией', 0, 255), cfgSlider('stroke', 'С какого места хода', 0, 192)),
          h('div', { class: 'stack' }, card('Частота', check(C.freqAuto, 'Подбирать по моторам', v => { C.freqAuto = v; save(true); }, 'Левый мотор даёт низкий гул, правый мелкую дрожь'), C.freqAuto ? [cfgSlider('freqLow', 'Для левого мотора', 10, 255), cfgSlider('freqHigh', 'Для правого мотора', 10, 255)] : cfgSlider('freq', 'Частота', 10, 255), slow && small('Ниже 100 курки отвечают заметно медленнее.'), cfgSlider('rate', 'Команд в секунду на курок', 0, 40, { show: v => v || 'авто' })),
            card('Основные моторы', cfgSlider('grip', 'Сила', 0, 200, { show: pct }), cfgSlider('gripMin', 'Подъём слабой вибрации', 0, 200)))),
        card('Как это соединяется', small('Курок умеет один эффект за раз. Программа меняет их по вибрации: сильный удар важнее обычной вибрации, вибрация важнее спокойного эффекта. Сопротивление и дрожь звучат вместе, потому что у режима отдачи есть своё постоянное сопротивление.'))],
        h('div', {}, btn('Вернуть настройки триггеров по умолчанию', async () => { if (!await ask('Вернуть настройки по умолчанию?', 'Все эффекты и ползунки на этой странице сбросятся.', 'Сбросить', true)) return; const d = await nDefaults(); C = { ...d, on: C.on, kind: C.kind, tray: C.tray, hide: C.hide, mode: C.mode, soft: C.soft, paddles: C.paddles }; save(true); }, 'ghost')))];
  },
  soft() {
    const s = C.soft, i = softIdx(S.btn), a = s.keys[i];
    const set = f => { f(); save(true); };
    const STICK = [[0, 'Обычный стик'], [1, 'Клавиши WASD'], [2, 'Стрелки'], [3, 'Мышь']];
    return [h('div', { class: 'row sp' }, h('div', {}, head('Клавиатура и мышь', 'Назначения работают, пока программа запущена и геймпад в DInput. Занятые кнопки и стики игра перестаёт видеть как геймпад.')), btn(s.on ? 'Включено' : 'Выключено', () => set(() => s.on = !s.on), s.on ? 'main' : '', { 'aria-pressed': String(s.on) })),
      h('div', { class: 'grid mapgrid' }, h('div', { class: 'card' }, padView(S.btn, k => s.keys[softIdx(k)].kind > 0, k => { S.btn = k; S.capture = null; draw(); })),
        h('div', { class: 'stack' }, card(keyName(S.btn), field('Что делает', pick(a.kind, [[0, 'Остаётся кнопкой геймпада'], [1, 'Клавиша'], [2, 'Мышь']], v => set(() => s.keys[i] = { kind: v, code: v === 1 ? 32 : v ? 1 : 0, mods: 0 }), 'Действие')),
          a.kind === 1 && [btn(S.capture ? 'Нажмите клавишу…' : softText(a), () => { S.mods = 0; S.capture = (c, m) => set(() => { a.code = c; a.mods = m; }); draw(); }, S.capture ? 'main' : '', { 'data-k': 'cap' }), small('Нажмите и введите клавишу или сочетание.'), h('details', {}, h('summary', {}, 'Выбрать из списка'), h('div', { class: 'stack' }, pick(a.code, [[0, 'Только Ctrl, Shift, Alt или Win'], ...VK], v => set(() => { a.code = v; if (!v && !a.mods) a.mods = 1; }), 'Клавиша'), h('div', { class: 'row' }, MODS.map(([m, t]) => check(a.mods & m, t, v => set(() => a.mods = v ? a.mods | m : a.mods & ~m))))))],
          a.kind === 2 && pick(a.code, MB, v => set(() => a.code = v), 'Кнопка мыши')),
        card('Стики', field('Левый', pick(s.left, STICK, v => set(() => s.left = v), 'Левый стик')), field('Правый', pick(s.right, STICK, v => set(() => s.right = v), 'Правый стик')), (s.left === 3 || s.right === 3) && slider('Скорость мыши', s.sens, 1, 100, v => { s.sens = v; save(); })),
        card('Гироскоп как мышь', pick(s.motion, [[0, 'Выключен'], [1, 'Всегда'], [2, 'Пока держу кнопку'], [3, 'Включать и выключать кнопкой']], v => set(() => s.motion = v), 'Гироскоп'), s.motion > 1 && field('Кнопка', pick(s.hold, SOFTKEYS.map((k, n) => [n, keyName(k)]), v => set(() => s.hold = v), 'Кнопка гироскопа')), s.motion > 0 && [slider('Чувствительность', s.gyro, 1, 100, v => { s.gyro = v; save(); }), h('div', { class: 'row' }, check(s.flipX, 'Обратить по горизонтали', v => { s.flipX = v; save(); }), check(s.flipY, 'Обратить по вертикали', v => { s.flipY = v; save(); }))])))];
  },
  map() {
    const k = Codec.key(cur.cfg, S.btn), set = v => edit(b => { if (k.type === 'macro' && v.type !== 'macro') Codec.setMacros(b, Codec.macros(b).filter(m => m.key !== S.btn)); Codec.setKey(b, S.btn, v); }), def = S.btn > 15 ? 4 : S.btn;
    const types = [['self', S.btn > 15 ? 'Ничего' : 'Работает как обычно'], ['pad', 'Другая кнопка'], ['turbo', 'Турбо'], ['macro', 'Макрос'], ['off', 'Отключена']];
    const mac = Codec.macros(cur.cfg);
    return [head('Кнопки', 'Назначения хранятся в профиле геймпада и работают без программы. Жёлтой рамкой отмечены изменённые кнопки.'), h('div', { class: 'grid mapgrid' }, h('div', { class: 'card' }, padView(S.btn, i => Codec.key(cur.cfg, i).type !== 'self', i => { S.btn = i; draw(); })),
      card(keyName(S.btn), h('select', { value: k.type, 'aria-label': 'Действие', onchange: e => { const t = e.target.value; if (t === 'macro') { if (mac.length > 4) { toast('В профиле помещается пять макросов.', true); return draw(); } edit(b => { Codec.setMacros(b, [...mac.filter(m => m.key !== S.btn), { key: S.btn, how: 1, steps: [{ t: 0, btn: 4, down: 1 }, { t: 80, btn: 4, down: 0 }] }]); Codec.setKey(b, S.btn, { type: 'macro' }); }); } else set({ type: t, to: k.to ?? def, rate: k.rate || 10, toggle: !!k.toggle }); } }, types.map(([v, t]) => h('option', { value: v }, t))),
        (k.type === 'pad' || k.type === 'turbo') && field(k.type === 'pad' ? 'Нажимает' : 'Часто нажимает', pick(k.to, PADKEYS, v => set({ ...k, to: v }), 'Кнопка')),
        k.type === 'turbo' && [slider('Нажатий в секунду', k.rate, 1, 30, v => { k.rate = v; Codec.setKey(cur.cfg, S.btn, k); touch(); }), seg(k.toggle, [[false, 'Пока держу'], [true, 'Включить и выключить нажатием']], v => set({ ...k, toggle: v }), 'Как работает турбо')],
        k.type === 'macro' && btn('Настроить макрос', () => { S.mac = Math.max(0, mac.findIndex(m => m.key === S.btn)); S.page = 'macro'; draw(); })))];
  },
  macro() {
    const l = Codec.macros(cur.cfg), m = l[S.mac = Math.min(S.mac, Math.max(l.length - 1, 0))];
    const put = f => edit(b => { const before = l.map(x => x.key); f(); try { Codec.setMacros(b, l); } catch (e) { toast(e.message, true); return; } before.filter(k => !l.some(x => x.key === k)).forEach(k => Codec.setKey(b, k, { type: 'self' })); l.forEach(x => Codec.setKey(b, x.key, { type: 'macro' })); });
    const free = ALL.filter(([k]) => !l.some(x => x.key === k) || m && k === m.key), total = l.reduce((n, x) => n + x.steps.length, 0);
    return [head('Макросы', 'До пяти макросов в профиле, всего 128 действий. Время каждого действия считается от нажатия кнопки.'),
      h('div', { class: 'row', style: 'margin-bottom:16px' }, l.length > 0 && seg(S.mac, l.map((x, i) => [i, keyName(x.key)]), v => { S.mac = v; draw(); }, 'Макрос'), btn('Добавить макрос', () => { const k = [...BACK, ...PADKEYS].find(([k]) => !l.some(x => x.key === k))[0]; put(() => { l.push({ key: k, how: 1, steps: [{ t: 0, btn: 4, down: 1 }, { t: 80, btn: 4, down: 0 }] }); S.mac = l.length - 1; }); }, 'sm', { disabled: l.length > 4 })),
      !m ? h('p', { class: 'mut' }, 'Макросов пока нет.') : card('', h('div', { class: 'grid two' }, field('Запускает кнопка', pick(m.key, free, v => put(() => m.key = v), 'Кнопка макроса')), field('Как работает', pick(m.how, [[1, 'Один раз при нажатии'], [2, 'По кругу: нажал — пошёл, нажал ещё раз — стоп'], [3, 'По кругу, пока держу']], v => put(() => m.how = v), 'Запуск'))),
        h('table', {}, h('tr', {}, ['Время, мс', 'Кнопка', 'Действие', ''].map(t => h('th', {}, t))), m.steps.map((s, i) => h('tr', {}, h('td', {}, num(s.t, 0, 655350, v => put(() => { s.t = Math.round(v / 10) * 10; m.steps.sort((a, b) => a.t - b.t); }), 'Время')), h('td', {}, pick(s.btn, PADKEYS, v => put(() => s.btn = v), 'Кнопка')), h('td', {}, pick(s.down, [[1, 'Нажать'], [0, 'Отпустить']], v => put(() => s.down = v), 'Действие')), h('td', {}, btn('Убрать', () => put(() => m.steps.splice(i, 1)), 'sm ghost', { disabled: m.steps.length < 2 }))))),
        h('div', { class: 'row sp' }, btn('Добавить нажатие', () => put(() => { const t = m.steps.at(-1).t + 50; m.steps.push({ t, btn: 4, down: 1 }, { t: t + 80, btn: 4, down: 0 }); }), 'sm', { disabled: total > 126 || m.steps.length > 62 }), btn('Удалить макрос', () => put(() => l.splice(S.mac, 1)), 'sm ghost bad')), small(`Занято действий: ${total} из 128.`))];
  },
  stick() {
    return [head('Стики', 'Кривая задаёт, как отклонение стика превращается в движение в игре. Точки можно тянуть мышью.'), h('div', { class: 'grid two' }, [0, 1].map(s => {
      const c = Codec.stick(cur.cfg, s), put = () => { Codec.setStick(cur.cfg, s, c); touch(); }, [el, paint] = curveBox(c, put);
      return h('section', { class: 'card stack ' + 'LR'[s] }, h('h2', { style: 'margin:0' }, ['Левый стик', 'Правый стик'][s]), seg(c.type, [[0, 'Обычная'], [1, 'Быстрая'], [2, 'Плавная'], [3, 'Своя']], t => { c.type = t; if (Codec.CURVES[t]) { [c.x0, c.y0, c.x1, c.y1] = Codec.CURVES[t]; c.zero = 0; } put(); draw(); }, 'Кривая'), el,
        slider('Мёртвая зона', c.zero, 0, 100, v => { c.zero = v; c.x0 = Math.max(c.x0, v); c.x1 = Math.max(c.x1, c.x0); if (v) c.type = 3; put(); paint(); }, { show: of127, done: draw }));
    }))];
  },
  trig() {
    return [head('Курки в профиле', 'Эффекты из памяти геймпада. Они работают без программы, в том числе в режиме Xbox.'), C.on && h('div', { class: 'note' }, 'Пока включены адаптивные триггеры, действуют эффекты с их страницы, а не эти.'), h('div', { class: 'grid two' }, [0, 1].map(s => {
      const t = Codec.trig(cur.cfg, s), r = Codec.stroke(cur.cfg, s), put = () => { Codec.setTrig(cur.cfg, s, t); touch(); };
      const done = re => { put(); if (re) draw(); };
      return h('section', { class: 'card stack ' + 'LR'[s] }, h('h2', { style: 'margin:0' }, SIDES[s]),
        t.mode === 5 ? [h('p', {}, 'Сейчас стоит режим «Вибрация».'), small('На Apex 4 он работает с постоянной силой, настраивается только частота. Точное повторение вибрации даёт страница «Адаптивные триггеры».'), slider('Частота', t.p[3], 1, 255, v => { t.p[3] = v; put(); }), slider('С какого места хода', t.p[0], 1, 200, v => { t.p[0] = v; put(); }), btn('Другой режим', () => { t.mode = 0; t.p = Codec.FRESH[0].slice(); done(true); }, 'sm')]
          : [effect(t, done, put, true), btn('Режим «Вибрация» из Space Station', () => { t.mode = 5; t.p = Codec.FRESH[5].slice(); t.filter = t.filter || 10; t.scale = t.scale || 50; done(true); }, 'sm ghost')],
        h('div', { class: 'layer' }, h('b', {}, 'Рабочий ход'), slider('Игра видит нажатие с', r.from, 0, 250, v => { r.from = Math.min(v, r.to - 5); Codec.setStroke(cur.cfg, s, r); touch(); }, { show: of255, done: draw }), slider('Полное нажатие при', r.to, 5, 255, v => { r.to = Math.max(v, r.from + 5); Codec.setStroke(cur.cfg, s, r); touch(); }, { show: of255, done: draw })));
    })), h('div', { style: 'margin-top:14px' }, btn('Сделать правый как левый', () => edit(b => { Codec.setTrig(b, 1, Codec.trig(b, 0)); Codec.setStroke(b, 1, Codec.stroke(b, 0)); }), 'sm'))];
  },
  vib() {
    const m = Codec.motor(cur.cfg), put = () => { Codec.setMotor(cur.cfg, m); touch(); };
    return [head('Вибрация', 'Пределы основных моторов в профиле. Они действуют и в режиме Xbox, и под управлением программы.'), h('div', { class: 'stack' }, card('', check(m.on, 'Вибрация включена', v => { m.on = v; put(); draw(); }), slider('Сила', m.scale, 0, 100, v => { m.scale = v; put(); }, { show: pct })),
      h('div', { class: 'grid two' }, [0, 1].map(i => h('section', { class: 'card stack ' + 'LR'[i] }, h('h2', { style: 'margin:0' }, ['Левый мотор', 'Правый мотор'][i]), slider('Самая слабая вибрация', m.min[i], 0, 255, v => { m.min[i] = Math.min(v, m.max[i]); put(); }, { done: draw, hint: 'Всё слабее поднимается до этого уровня' }), slider('Самая сильная вибрация', m.max[i], 0, 255, v => { m.max[i] = Math.max(v, m.min[i]); put(); }, { done: draw })))),
      h('div', { class: 'row' }, btn('Полный диапазон', () => { Object.assign(m, { on: true, min: [0, 0], max: [255, 255], scale: 100 }); put(); draw(); }), btn('Как с завода', () => { Object.assign(m, { on: true, min: [74, 100], max: [255, 240], scale: 60 }); put(); draw(); }), btn('Проверить левый', () => tryIt(255, 0)), btn('Проверить правый', () => tryIt(0, 255)), small('Проверка показывает то, что уже записано в геймпад.')))];
  },
  gyro() {
    const g = Codec.gyro(cur.cfg), put = re => { Codec.setGyro(cur.cfg, g); re ? draw() : touch(); };
    return [head('Гироскоп', 'Наклон геймпада двигает стик. Это делает сам геймпад, программа для этого не нужна.'), card('', field('Управляет', pick(g.to, [[0, 'Ничем, выключен'], [1, 'Левым стиком'], [2, 'Правым стиком']], v => { g.to = v; put(true); }, 'Куда идёт гироскоп')),
      g.to > 0 && [seg(g.race, [[0, 'Прицел'], [1, 'Руль']], v => { g.race = v; put(true); }, 'Для чего'), seg(g.hold, [[0, 'Нажал — включил, ещё раз — выключил'], [1, 'Работает, пока держу']], v => { g.hold = v; put(true); }, 'Как включается'), field('Кнопка', pick(g.key, ALL, v => { g.key = v; put(); }, 'Кнопка гироскопа')),
        slider('Чувствительность по горизонтали', g.x, 1, 100, v => { g.x = v; put(); }), slider('Чувствительность по вертикали', g.y, 1, 100, v => { g.y = v; put(); }), slider('Компенсация мёртвой зоны стика', g.zero, 1, 100, v => { g.zero = v; put(); }, { hint: 'Поднимите, если мелкие наклоны игра не замечает' })]),
      h('p', { class: 'mut small', style: 'margin-top:12px' }, 'Гироскоп как мышь настраивается на странице «Клавиатура и мышь».')];
  },
  light() {
    const v = Codec.light(cur.led), put = (re, each) => { Codec.setLight(cur.led, v, each); re ? draw() : touch(); };
    if (!v.known) return [head('Подсветка', ''), card('', h('p', {}, 'Стоит режим ' + v.mode + ', которого программа не знает.'), btn('Заменить на ровный свет', () => { Object.assign(v, { mode: 5, colors: ['#ffffff'], bright: v.bright || 50 }); put(true); }))];
    const mode = m => { const c = v.colors.length ? v.colors : ['#0000ff']; v.mode = m; v.colors = m === 3 && c.length < 2 ? [c[0], '#ff0000'] : m > 3 ? [c[0]] : c.slice(0, 5); if (!v.time || v.time < 2) v.time = 15; if (!v.bright) v.bright = 50; put(true); };
    const many = v.mode === 2 || v.mode === 3, max = v.mode === 2 ? 5 : 10;
    return [head('Подсветка', 'У геймпада четыре лампы. Настройка своя в каждом профиле.'), card('', seg(v.mode, Object.entries(Codec.MODES).map(([k, t]) => [+k, t]), mode, 'Режим'),
      v.mode !== 6 && [h('div', { class: 'lamps' }, v.colors.map((c, i) => h('label', {}, many ? 'Цвет ' + (i + 1) : 'Цвет', h('input', { type: 'color', class: 'sw', value: c, onchange: e => { v.colors[i] = e.target.value; put(true); } }))), many && btn('Добавить', () => { v.colors.push('#ffffff'); put(true); }, 'sm', { disabled: v.colors.length >= max }), many && btn('Убрать', () => { v.colors.pop(); put(true); }, 'sm', { disabled: v.colors.length < 2 + (v.mode === 3) })),
        v.mode === 5 && h('details', { open: new Set(v.lamps).size > 1 }, h('summary', {}, 'Свой цвет у каждой лампы'), h('div', { class: 'lamps' }, v.lamps.map((c, i) => h('label', {}, 'Лампа ' + (i + 1), h('input', { type: 'color', class: 'sw', value: c, onchange: e => { v.lamps[i] = e.target.value; put(true, true); } }))))),
        slider('Яркость', v.bright, 0, 100, x => { v.bright = x; put(false, true); }, { show: pct }), v.mode !== 5 && slider('Длительность', v.time, 1, 100, x => { v.time = x; put(); }, { hint: 'Чем больше, тем медленнее' })])];
  },
  lib() {
    const L = S.lib; if (!L.ready) { L.ready = true; Promise.all([nList('profiles'), nList('backups')]).then(([p, b]) => { L.p = p; L.b = b; draw(); }, e => toast(String(e.message || e), true)); }
    const take = (k, n) => nRead(k, n).then(openFile).catch(e => toast(e.message || String(e), true)), again = () => { L.ready = false; draw(); };
    const row = (k, n) => h('div', { class: 'item' }, h('div', {}, n), h('div', { class: 'row' }, btn('Открыть', () => take(k, n), 'sm'), btn('Удалить', async () => { if (await ask('Удалить «' + n + '»?', 'Файл удалится с диска. Вернуть его будет нельзя.', 'Удалить', true)) { await nDelete(k, n).catch(e => toast(String(e.message || e), true)); again(); } }, 'sm ghost bad')));
    const nm = h('input', { type: 'text', maxlength: 60, value: Codec.name(cur.cfg), 'aria-label': 'Имя файла' });
    return [head('Профили и копии', 'Перед каждой записью программа сохраняет копию того, что было в геймпаде.'), h('div', { class: 'stack' },
      card('Имя профиля ' + (cur.slot + 1), h('div', { class: 'row' }, h('input', { type: 'text', maxlength: 8, style: 'max-width:220px', value: Codec.name(cur.cfg), 'aria-label': 'Имя профиля', onchange: e => { Codec.setName(cur.cfg, e.target.value); touch(); } }), small('До восьми знаков, хранится в геймпаде.'))),
      card('Сохранить или открыть', h('div', { class: 'row' }, h('div', { style: 'flex:1;min-width:200px' }, nm), btn('Сохранить в программу', async () => { try { await nWrite('profiles', nm.value, snapshot()); toast('Сохранено'); again(); } catch (e) { toast(e.message || String(e), true); } }), btn('Сохранить в файл', () => nExport((nm.value || 'Apex 4').replace(/[<>:"/\\|?*]/g, '_') + '.json', snapshot()).then(ok => ok && toast('Файл сохранён'), e => toast(String(e.message || e), true))),
        btn('Открыть файл', () => { const f = h('input', { type: 'file', accept: '.json,.fdg' }); f.onchange = async () => { try { if (f.files[0]) openFile(await f.files[0].text()); } catch (e) { toast(e.message, true); } }; f.click(); })), small('Открываются и профили .fdg из Space Station.')),
      card('Сохранённые профили', L.p?.length ? h('div', { class: 'list' }, L.p.map(n => row('profiles', n))) : small('Пока пусто.')), card('Автоматические копии', L.b?.length ? h('div', { class: 'list' }, L.b.map(n => row('backups', n))) : small('Появятся после первой записи.')))];
  },
  dev() {
    const s = S.set, put = x => work('Записываю…', async () => { S.set = await job('set', { sleep: s.sleep, quick: s.quick, ...x }); });
    return [head('Геймпад', 'Общие настройки, одинаковые для всех профилей. Они применяются сразу.'), h('div', { class: 'stack' },
      card('Режим', h('p', { style: 'margin:0' }, S.st.pad ? 'Сейчас DInput.' : S.st.xbox ? 'Сейчас Xbox. Профили можно менять и так: на время записи программа сама переключит геймпад.' : 'Геймпад не подключён.'), h('div', { class: 'row' }, btn('Перевести в DInput', toD, '', { disabled: !!S.st.pad }), btn('Вернуть в Xbox', async () => { if (C.on || C.soft.on) { toast('Сначала выключите адаптивные триггеры и клавиатуру с мышью: им нужен DInput.', true); return; } if (dirty().length && !await ask('Вернуть в Xbox?', 'Незаписанные правки останутся в окне. Записать их можно и в режиме Xbox.', 'Вернуть')) return; nMode('x'); }, '', { disabled: !S.st.pad }))),
      s ? card('Сон и профили', field('Засыпать через', pick(s.sleep, [[1, '1 минуту'], [5, '5 минут'], [15, '15 минут'], [60, '1 час'], [180, '3 часа'], [0, 'Никогда']], v => put({ sleep: v }), 'Время до сна')), check(s.quick, 'Менять профиль кнопками Select и A, B, X, Y', v => put({ quick: v }))) : card('Сон и профили', small('Геймпад не ответил на этот запрос.'), btn('Спросить ещё раз', () => load(cur.slot), 'sm')),
      card('Калибровка стиков и курков', S.cal ? [h('p', { style: 'margin:0' }, 'Сделайте каждым стиком несколько полных кругов по краю, затем по нескольку раз нажмите курки до конца. Отпустите всё и нажмите «Готово».'), btn('Готово', () => work('Заканчиваю калибровку…', async () => { await job('calibrate', { on: false }); S.cal = false; toast('Калибровка закончена'); }), 'main')]
        : [small('Помогает, если стик сам уходит в сторону или не доходит до края.'), btn('Начать калибровку', async () => { if (await ask('Начать калибровку?', 'Положите геймпад и не трогайте стики, потом нажмите «Начать». Старая калибровка заменится.', 'Начать')) work('Начинаю калибровку…', async () => { await job('calibrate', { on: true }); S.cal = true; }); })]))];
  },
  test() {
    return [head('Проверка', 'Что геймпад отправляет прямо сейчас. Нужен режим DInput.'), h('div', { class: 'grid mapgrid' }, h('div', { class: 'card', id: 'tpad' }, padView(-1, () => false)), h('div', { class: 'stack' }, card('Курки', [['tl0', 'Левый'], ['tr0', 'Правый']].map(([k, t]) => h('div', { class: 'mt' }, h('span', {}, t), h('div', {}, h('i', { id: 'b_' + k })), h('output', { id: 'o_' + k }, '0')))),
      card('Стики', h('div', { class: 'row' }, ['ls', 'rs'].map(k => h('svg', { class: 'stickv', viewBox: '0 0 100 100' }, h('circle', { cx: 50, cy: 50, r: 46, fill: 'none', stroke: '#4a505c' }), h('circle', { id: k, cx: 50, cy: 50, r: 5, fill: k === 'ls' ? '#62c6bd' : '#f08a6c' }))))), sensorCard(),
      card('Моторы', h('div', { class: 'row' }, btn('Левый', () => tryIt(220, 0)), btn('Правый', () => tryIt(0, 220)), btn('Оба', () => tryIt(220, 220))))))];
  },
  app() {
    const P = [[0, 'Не назначена'], [4096, 'A'], [8192, 'B'], [16384, 'X'], [32768, 'Y'], [256, 'LB'], [512, 'RB'], [64, 'L3'], [128, 'R3'], [32, 'Back'], [16, 'Start'], [1024, 'Guide'], [1, 'Вверх'], [2, 'Вниз'], [4, 'Влево'], [8, 'Вправо']];
    if (S.auto === undefined) { S.auto = false; nAutostart('').then(v => { S.auto = v; draw(); }, () => {}); }
    if (S.fly === undefined) { S.fly = null; nFly().then(f => { S.fly = f; draw(); }, () => {}); }
    return [head('Программа', ''), h('div', { class: 'stack' }, card('Режим геймпада', check(C.mode, 'Переводить геймпад в DInput самой и возвращать в Xbox', v => { C.mode = v; save(); }, 'Туда — когда включаете адаптивные триггеры, обратно — когда выключаете их или закрываете программу. Для перевода в DInput нужен драйвер из Space Station, её служба и окно не нужны.'), check(C.hide, 'Прятать настоящий геймпад от игр через HidHide', v => { C.hide = v; save(); }, 'Чтобы игра видела только виртуальный геймпад. При выключении он вернётся.')),
      flyCard(),
      card('Окно', check(C.tray, 'При закрытии прятать в трей', v => { C.tray = v; save(); }), check(S.auto, 'Запускать вместе с Windows', async v => { try { S.auto = await nAutostart(v ? 'on' : 'off'); } catch (e) { toast(String(e.message || e), true); } draw(); })),
      card('Журнал', small('Если что-то не сработало, сохраните журнал: в нём видно, что ответил геймпад.'), btn('Сохранить журнал', async () => { try { if (await nExport('Apex4Studio-log.json', await nLog())) toast('Журнал сохранён'); } catch (e) { toast(String(e.message || e), true); } }, 'sm')),
      card('Задние кнопки на виртуальном геймпаде', small('Действуют для тех M1–M4, которые в профиле геймпада свободны. Назначения из профиля важнее.'), h('div', { class: 'grid two' }, C.paddles.map((v, i) => field('M' + (i + 1), pick(v, P, x => { C.paddles[i] = x; save(); }, 'Кнопка M' + (i + 1)))))))];
  },
};

// ---------- Живые показания ----------
const set = (id, v, max = 255) => { const b = $('#b_' + id); if (b) { b.style.width = v / max * 100 + '%'; $('#o_' + id).textContent = v; } };
function live() {
  const s = S.st, st = $('#stat');
  const gc = $('#gcol'); if (gc) gc.style.background = s.color || 'transparent';
  if (st) {
    const L = [[s.pad ? 'ok' : s.padErr && !s.moving ? 'no' : '', s.pad ? 'Геймпад: ' + s.pad : s.moving || (s.xbox ? 'Геймпад в режиме Xbox' + (s.replug ? '. ' + REPLUG : '') : s.padErr || 'Ищу геймпад…')], [s.virt ? 'ok' : s.virtErr ? 'no' : '', s.virt ? `Виртуальный ${s.ds ? 'DualSense' : 'Xbox 360'} подключён, игры видят его${s.sound ? s.soundOn ? ' и шлют звуковую вибрацию' : '. Звуковая вибрация готова' : ''}` : s.virtErr || 'Виртуальный геймпад появится вместе с настоящим'], ...(s.ds && s.asleep ? [['no', 'Гироскоп молчит. Включите датчики на странице «Проверка»']] : []), [s.hidden ? 'ok' : s.hideErr ? 'no' : '', s.hidden ? 'Настоящий геймпад спрятан от игр' : s.hideErr ? 'Геймпад не спрятан: ' + s.hideErr : 'Настоящий геймпад виден всем программам']], key = JSON.stringify(L);
    if (st.dataset.s !== key) { st.dataset.s = key; st.replaceChildren(...(C?.on || C?.soft.on || s.virtErr ? L : L.slice(0, 1)).map(([c, t]) => h('div', { class: 'st ' + c }, t))); }
    [...BARS, ...HAPS].forEach(([k]) => set(k, s[k] || 0)); $('#rate').textContent = tr(`Отчётов в секунду: ${s.hz || 0}. Команд: ${s.cmds || 0}. Частота курков: ${s.tone || '—'}. Ошибок: ${s.fails || 0}.`);
  }
  if (S.page === 'test') { const r = s.raw, k = s.keys || 0; document.querySelectorAll('#tpad .b').forEach(g => g.classList.toggle('press', !!(k >> softIdx(+g.dataset.b) & 1))); if (r) { (s.gyro || []).forEach((v, i) => set('g' + i, Math.min(Math.abs(Math.round(v)), 500), 500)); const ac = $('#acc'), az = $('#asleep'); if (az) az.hidden = !s.asleep; if (ac && s.accel) ac.textContent = s.asleep ? '' : 'Ускорение: ' + s.accel.map(v => v.toFixed(2)).join(' / ') + ' g'; set('tl0', r.LT); set('tr0', r.RT); for (const [id, x, y] of [['ls', r.LX, r.LY], ['rs', r.RX, r.RY]]) { const e = $('#' + id); e?.setAttribute('cx', 50 + x / 32768 * 46); e?.setAttribute('cy', 50 - y / 32768 * 46); } } }
  const side = $('#side'), t = linkText(); if (side && side.textContent !== tr(t.join(''))) side.replaceChildren(...t.map(x => h('span', {}, x)));
}
async function poll() {
  for (;;) {
    if (!document.hidden) try {
      const was = S.st; S.st = await nState();
      const key = s => [!!s.pad, s.moving, s.xbox, s.ds, s.sound, s.noUSB, !!s.virtErr].join(); if (key(was) !== key(S.st) && !S.capture) draw(); else live();
      if (S.st.pad && S.st.conn !== S.conn && !S.busy && !S.st.visit) { S.conn = S.st.conn; if (cur && dirty().length) { toast('Геймпад снова подключён. Незаписанные правки на месте.'); draw(); } else await load(-1, 'Читаю настройки геймпада…'); }
      // Профиль могли сменить кнопками на геймпаде.
      if (S.st.pad && cur && !S.busy && !S.st.visit && S.st.slot >= 0 && S.st.slot !== S.active) { const a = S.active = S.st.slot; if (!dirty().length) await load(a, 'Геймпад переключён на профиль ' + (a + 1) + '…'); else toast('На геймпаде включён профиль ' + (a + 1) + '. Правки относятся к профилю ' + (cur.slot + 1) + '.'); }
    } catch {}
    await wait(S.page === 'test' ? 40 : 100);
  }
}
window.__S = S;
(async () => { C = await nConfig(); Lang.set(Lang.pick(C.lang)); draw(); poll(); })();
})();
