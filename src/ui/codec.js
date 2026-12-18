// Профиль Apex 4: правим байты прямо в образе, который отдал геймпад. Всё, чего не понимаем, остаётся нетронутым.
const Codec = (() => {
  const hex = b => Array.from(b, x => x.toString(16).padStart(2, '0')).join('');
  const unhex = s => { if (typeof s !== 'string' || s.length % 2 || /[^0-9a-f]/i.test(s)) throw new Error('Файл профиля повреждён'); return Uint8Array.from(s.match(/../g) || [], x => parseInt(x, 16)); };
  const KEY = 13, JOY = 109, TRG = 123, GYRO = 137, MOT = 145, AUTO = 185, RND = 225, MAC = 230, MACLEN = 538, NAME = 770, LED = 20;
  const SELF = 255, OFF = 254, MACRO = 32;
  const known = b => b.length >= 790 && (b[1] === 3 && b[0] < 3 || b[0] === 3 && b[1] < 3);
  const lim = (v, a, b) => Math.max(a, Math.min(b, Math.round(+v) || 0));

  function key(b, i) {
    const [m, tt, t] = b.slice(KEY + i * 3, KEY + i * 3 + 3);
    if (m === MACRO) return { type: 'macro' };
    if (m === OFF) return { type: 'off' };
    const to = m >= 32 ? i : m;
    if (t) return { type: 'turbo', to, rate: t, toggle: tt === 2 };
    return to === i ? { type: 'self' } : { type: 'pad', to };
  }
  function setKey(b, i, k) {
    const o = KEY + i * 3, w = { self: [SELF, 1, 0], off: [OFF, 0, 0], macro: [MACRO, 0, 0] }[k.type] || [k.to === i ? SELF : k.to, k.type === 'turbo' ? (k.toggle ? 2 : 1) : 1, k.type === 'turbo' ? lim(k.rate, 1, 30) : 0];
    b.set(w, o);
  }
  const stick = (b, s) => { const [type, zero, x0, y0, x1, y1, end] = b.slice(JOY + s * 7, JOY + s * 7 + 7); return { type, zero, x0: Math.max(zero, x0), y0, x1, y1, end }; };
  const setStick = (b, s, c) => b.set([c.type, c.zero, c.x0, c.y0, c.x1, c.y1, c.end], JOY + s * 7);
  const CURVES = { 0: [64, 64, 127, 127], 1: [64, 96, 127, 127], 2: [64, 32, 127, 127] };

  const stroke = (b, s) => { const o = TRG + s * 7; return { from: b[o + 1], to: b[o + 6] }; };
  function setStroke(b, s, v) { const o = TRG + s * 7; b[o + 1] = b[o + 2] = v.from; b[o + 3] = 0; b[o + 4] = b[o + 6] = v.to; b[o + 5] = 255; }
  // Порядок режимов как в Space Station: обычный, гонка, отдача, снайпер, упор, вибрация.
  const FRESH = [[0, 0, 0, 0, 0], [0, 30, 0, 0, 0], [0, 1, 50, 15, 1], [50, 30, 1, 0, 1], [80, 255, 0, 1, 0], [1, 10, 1, 90, 0]];
  const trig = (b, s) => { const o = AUTO + s * 20; return { mode: b[o], p: Array.from(b.slice(o + 10, o + 15)), filter: b[o + 2], scale: b[o + 3] }; };
  function setTrig(b, s, t) {
    const o = AUTO + s * 20; b[o] = t.mode; b.set(t.p, o + 10); b[o + 1] = t.mode === 5 ? 2 : 0;
    if (t.mode === 5) { b[o + 2] = t.filter; b[o + 3] = t.scale; b.set([...t.p.slice(0, 4), 0], o + 4); }
  }
  const motor = b => ({ on: b[MOT] === 0, min: [b[MOT + 2], b[MOT + 6]], max: [b[MOT + 3], b[MOT + 7]], scale: b[MOT + 8] });
  function setMotor(b, m) { b[MOT] = m.on ? 0 : 1; [0, 1].forEach(i => { b[MOT + 2 + i * 4] = m.min[i]; b[MOT + 3 + i * 4] = m.max[i]; b[MOT + 4 + i * 4] = m.scale; }); }
  const gyro = b => ({ to: b[GYRO], key: b[GYRO + 1], hold: b[GYRO + 2], zero: b[GYRO + 3], x: b[GYRO + 4], y: b[GYRO + 5], race: b[GYRO + 6], key2: b[GYRO + 7] });
  const setGyro = (b, g) => b.set([g.to, g.key, g.hold, g.zero, g.x, g.y, g.race, g.key2], GYRO);

  function macros(b) {
    const a = b.slice(MAC, MAC + MACLEN), n = a[0]; if (n > 5) return [];
    const out = [];
    for (let i = 0; i < n; i++) {
      const o = 6 + a[1 + i] * 4; if (o + 4 > a.length) break;
      const cnt = Math.min(a[o + 1] | a[o + 2] << 8, Math.floor((a.length - o - 4) / 4)), steps = [];
      for (let k = 0; k < cnt; k++) { const p = o + 4 + k * 4; steps.push({ t: (a[p] | a[p + 1] << 8) * 10, btn: a[p + 2], down: a[p + 3] }); }
      out.push({ key: a[o], how: a[o + 3], steps });
    }
    return out;
  }
  function setMacros(b, list) {
    const e = checkMacros(list); if (e) throw new Error(e);
    const a = new Uint8Array(MACLEN).fill(255); a.fill(0, 0, 6); a[0] = list.length; let at = 0;
    list.forEach((m, i) => {
      a[1 + i] = at; let o = 6 + at * 4; const s = m.steps.slice().sort((x, y) => x.t - y.t);
      a.set([m.key, s.length & 255, s.length >> 8, m.how], o);
      for (const k of s) { o += 4; const t = lim(k.t / 10, 0, 65535); a.set([t & 255, t >> 8, k.btn, k.down], o); }
      at += s.length + 1;
    });
    b.set(a, MAC);
  }
  function checkMacros(l) {
    if (l.length > 5) return 'В профиле помещается пять макросов.';
    if (l.reduce((n, m) => n + m.steps.length, 0) > 128) return 'Во всех макросах вместе помещается 128 действий.';
    if (l.some(m => m.steps.length > 64)) return 'В одном макросе помещается 64 действия.';
    if (l.some(m => !m.steps.length)) return 'В макросе нет ни одного действия.';
    return '';
  }
  const name = b => { let s = ''; for (let i = 0; i < 16; i += 2) { const c = b[NAME + i] | b[NAME + i + 1] << 8; if (!c || c === 0xffff) break; s += String.fromCharCode(c); } return s.trim(); };
  function setName(b, s) { b.fill(0, NAME, NAME + 16); [...s.slice(0, 8)].forEach((c, i) => { const v = c.charCodeAt(0); b[NAME + i * 2] = v & 255; b[NAME + i * 2 + 1] = v >> 8; }); }
  // Новый номер версии: Space Station увидит, что профиль меняли не она.
  function bump(b) { const r = ((b[RND] << 8 | b[RND + 1]) + 1) & 0x7fff; b[RND] = r >> 8; b[RND + 1] = r & 255; }

  // Подсветка: 4 лампы, у каждой до 10 цветов, которые сменяют друг друга.
  const MODES = { 2: 'Дыхание', 3: 'Переливы', 4: 'Вспышка от кнопок', 5: 'Ровный свет', 6: 'Выключена' };
  const unit = (l, g, u) => LED + g * 30 + u * 3, rgb = (l, g, u) => '#' + hex(Array.from(l.slice(unit(l, g, u), unit(l, g, u) + 3), v => Math.min(255, Math.round(v * 2.55))));
  const part = v => Math.round(v / 2.55); // в геймпаде яркость каждого цвета от 0 до 100
  function light(l) {
    const mode = l[8], end = Math.min(l[4], 9), n = mode === 2 ? Math.floor(end / 2) + 1 : mode === 3 ? end + 1 : mode === 6 ? 0 : 1;
    return { mode, time: l[5], bright: l[6], colors: Array.from({ length: n }, (_, i) => rgb(l, 0, mode === 2 ? i * 2 : i)), lamps: [0, 1, 2, 3].map(g => rgb(l, g, 0)), known: !!MODES[mode] };
  }
  function setLight(l, v, each) {
    const bytes = c => [1, 3, 5].map(i => part(parseInt(c.slice(i, i + 2), 16)));
    l[2] = v.mode === 4 ? 1 : 0; l[3] = 0; l[5] = v.time; l[6] = v.bright; l[7] = 4; l[8] = v.mode; l.fill(0, LED);
    const n = v.colors.length; l[4] = v.mode === 2 ? n * 2 - 1 : v.mode === 3 ? n - 1 : v.mode === 4 ? 1 : 0;
    if (v.mode === 6) return;
    for (let g = 0; g < 4; g++) if (v.mode === 5 && each) l.set(bytes(v.lamps[g]), unit(l, g, 0));
      else v.colors.forEach((c, i) => l.set(bytes(c).map(x => v.mode === 4 && g % 2 ? Math.round(x * .8) : x), unit(l, g, v.mode === 2 ? i * 2 : i)));
  }
  const b64 = s => Uint8Array.from(atob(s), c => c.charCodeAt(0));
  // Файл .fdg из Space Station накладываем на образ геймпада.
  function fromFdg(o, b, l) {
    const c = o.Config || o, n = v => lim(v, 0, 255); if (!c.KeyMapping || !c.Basic) throw new Error('Это не профиль Apex 4');
    const list = (c.Macro?.ListMacro || []).map(m => ({ key: m.Btn, how: m.TriggerType, steps: m.ListStep.map(s => ({ t: s.TriggerTime, btn: s.Btn, down: s.State })) }));
    c.KeyMapping.forEach(k => {
      if (!(k.KeyId >= 0 && k.KeyId < 32)) return; const to = +k.MapData;
      setKey(b, k.KeyId, k.MapType === 5 ? { type: 'macro' } : k.MapType === 3 ? { type: 'turbo', to, rate: k.Turbo, toggle: k.TurboType === 2 } : k.MapType ? { type: 'off' } : { type: 'pad', to: to >= 0 && to < 32 ? to : k.KeyId });
    });
    [c.JoyMapping.LeftJoystic, c.JoyMapping.RightJoystic].forEach((j, s) => { const q = j.Curve; setStick(b, s, { type: n(q.Type), zero: n(q.Zero), x0: n(q.Point0_X), y0: n(q.Point0_Y), x1: lim(q.Point1_X, 0, 127), y1: lim(q.Point1_Y, 0, 127), end: n(q.End) }); });
    [c.TriggerMapping.LeftTrigger, c.TriggerMapping.RightTrigger].forEach((t, s) => {
      setStroke(b, s, { from: n(t.curve.Zero), to: n(t.curve.End) }); const a = t.AutoTrigger;
      setTrig(b, s, { mode: n(a.Mode), p: a.MixedParams.slice(0, 5).map(n), filter: n(a.VibrationBind.minFilter), scale: n(a.VibrationBind.scale) });
    });
    const m = c.Basic.Motor; setMotor(b, { on: m.MainSwitch, min: [n(m.LeftMotor.Min), n(m.RightMotor.Min)], max: [n(m.LeftMotor.Max), n(m.RightMotor.Max)], scale: lim(m.RightMotor.Scale, 0, 100) });
    const g = c.MotionMapping; setGyro(b, { to: g.MapType > 2 ? 0 : n(g.MapType), key: n(g.OpenKeyId), hold: n(g.OpenMapMethod), zero: n(g.Zero), x: n(g.SensityX), y: n(g.SensityY), race: n(g.Mode), key2: n(g.OpenKeyExtId) });
    setMacros(b, list); setName(b, (o.Name || c.Name || '').replace(/\uffff/g, ''));
    const L = c.Basic.NewLedConfig;
    if (L && L.LedGroups?.length) { l.set([n(L.Type), n(L.Loop_start), n(L.Loop_end), n(L.Loop_time), n(L.Light_scale), n(L.Rgb_num), n(L.LedMode)], 2); L.LedGroups.slice(0, 16).forEach((G, i) => (G?.Units || []).slice(0, 10).forEach((u, k) => l.set([n(u.R), n(u.G), n(u.B)].map(part), unit(l, i, k)))); }
  }
  return { hex, unhex, known, lim, key, setKey, stick, setStick, CURVES, stroke, setStroke, FRESH, trig, setTrig, motor, setMotor, gyro, setGyro, macros, setMacros, checkMacros, name, setName, bump, MODES, light, setLight, fromFdg, b64 };
})();
if (typeof module !== 'undefined') module.exports = Codec;
