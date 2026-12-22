package main

import "time"

// Настройки. Уровни вибрации и силы 0–255, коэффициенты в процентах.
type Config struct {
	On        bool      `json:"on"`
	CoefL     int       `json:"coefL"`
	CoefR     int       `json:"coefR"`
	SrcL      int       `json:"srcL"` // 0 сильнейший из двух моторов, 1 левый, 2 правый
	SrcR      int       `json:"srcR"`
	Threshold int       `json:"threshold"`
	Min       int       `json:"min"`
	Max       int       `json:"max"`
	Freq      int       `json:"freq"`
	FreqAuto  bool      `json:"freqAuto"` // частота по соотношению моторов
	FreqLow   int       `json:"freqLow"`  // гудит только левый
	FreqHigh  int       `json:"freqHigh"` // дрожит только правый
	Start     int       `json:"start"`    // начальная сила
	Stroke    int       `json:"stroke"`
	Ramp      int       `json:"ramp"` // на каком проценте хода сила становится полной, 0 — сразу
	Grip      int       `json:"grip"`
	GripMin   int       `json:"gripMin"` // с какой силы начинают основные моторы
	Rate      int       `json:"rate"`    // команд в секунду на курок, 0 — подобрать по частоте
	Paddles   [4]uint16 `json:"paddles"`
	Tray      bool      `json:"tray"`
	Hide      bool      `json:"hide"`    // прятать настоящий геймпад через HidHide
	Kind      int       `json:"kind"`    // 0 виртуальный Xbox, 1 виртуальный DualSense
	DSForce   int       `json:"dsForce"` // сила сопротивления в эффектах игры, проценты
	DSShake   int       `json:"dsShake"`
	DSTouch   int       `json:"dsTouch"` // нажатие тачпада: 0 нет, 1–4 кнопки M1–M4, 5 вместо Select, больше 255 — кнопка из keyfind.go
	Sense     int       `json:"sense"`   // чем будить датчики: 0 ничем, 1–3 способы из sensor.go
	NoMouse   bool      `json:"noMouse"` // глушить мышь, которой геймпад двигает курсор от гироскопа
	Light     int       `json:"glow"`    // подсветкой управляет игра: 0 нет, 1–3 способ из light.go, 4–5 без записи во флеш
	LightMs   int       `json:"glowMs"`  // сколько геймпад молчит после смены цвета
	LightMax  int       `json:"lightMax"`
	Lang      string    `json:"lang"`      // язык окна: ru, en или пусто — как в Windows
	LightIdle bool      `json:"lightIdle"` // устарело: подсветка теперь только по кабелю, где ждать простоя не нужно
	LightGap  int       `json:"lightGap"`  // устарело: по кабелю пауза постоянная (wiredEvery), через приёмник подсветка выключена
	Loop1     int       `json:"loop1"`     // сколько мс геймпад крутит круг из десяти цветов при «времени цикла» 1 и 3; 0 — не измерено
	Loop3     int       `json:"loop3"`
	DSSound   bool      `json:"dsSound"` // полный DualSense: вибрация из звука игры
	HapMin    int       `json:"hapMin"`  // границы силы моторов для такой вибрации, проценты
	HapMax    int       `json:"hapMax"`
	HapGain   int       `json:"hapGain"`
	HapGate   int       `json:"hapGate"`
	HapKick   int       `json:"hapKick"`  // добавка в начале удара
	HapSplit  bool      `json:"hapSplit"` // делить по высоте звука, а не по сторонам
	Mode      bool      `json:"mode"`     // самим переводить геймпад в DInput и обратно
	Mix       [2]Mix    `json:"mix"`      // что делает каждый курок без вибрации, с ней и при сильном ударе
	Soft      Soft      `json:"soft"`     // клавиатура и мышь
}

// Effect — режим курка из исходной программы: 0 обычный, 1 гонка, 2 отдача, 3 снайпер, 4 упор.
type Effect struct {
	Mode int    `json:"mode"`
	P    [5]int `json:"p"`
}

// Mix: спокойный эффект, ответ на вибрацию и эффект для сильной вибрации.
type Mix struct {
	Quiet    Effect `json:"quiet"`
	Answer   int    `json:"answer"` // 0 отдача, 1 сопротивление, 2 не отвечать
	Keep     bool   `json:"keep"`   // под вибрацией оставлять сопротивление спокойного эффекта
	Strong   Effect `json:"strong"`
	StrongAt int    `json:"strongAt"` // с какой вибрации, 0 выключает
	StrongMs int    `json:"strongMs"` // сколько держать после удара
}

func (e *Effect) fix() {
	if e.Mode < 0 || e.Mode > 4 {
		e.Mode = 0
	}
	top := [5]int{192, 255, 255, 255, 255}
	if e.Mode == 4 {
		top[0] = 200
	}
	for i := range e.P {
		clamp(&e.P[i], 0, top[i])
	}
	if e.Mode == 0 {
		e.P = [5]int{}
	}
}

var defaults = Config{On: true, CoefL: 100, CoefR: 100, Threshold: 10, Min: 10, Max: 200, Freq: 200, FreqAuto: true, FreqLow: 90, FreqHigh: 220, Start: 0, Stroke: 0, Ramp: 40, Grip: 100, GripMin: 60, Hide: true, Mode: true, DSForce: 100, DSShake: 100, DSSound: true, LightMax: 50, LightGap: 15, HapMin: 10, HapMax: 50, HapGain: 100, HapGate: 2, HapKick: 25,
	Mix: [2]Mix{{Keep: true, StrongMs: 250}, {Keep: true, StrongMs: 250}}, Soft: Soft{Sens: 50, Gyro: 30}}

func clamp(v *int, lo, hi int) { *v = min(max(*v, lo), hi) }

func (c *Config) fix() {
	clamp(&c.CoefL, 0, 300)
	clamp(&c.CoefR, 0, 300)
	clamp(&c.SrcL, 0, 2)
	clamp(&c.SrcR, 0, 2)
	clamp(&c.Threshold, 0, 250)
	clamp(&c.Max, 1, 255)
	clamp(&c.Min, 1, c.Max)
	clamp(&c.Freq, 1, 255)
	clamp(&c.FreqLow, 1, 255)
	clamp(&c.FreqHigh, c.FreqLow, 255)
	clamp(&c.Start, 0, 255)
	clamp(&c.Stroke, 0, 192)
	clamp(&c.Ramp, 0, 100)
	clamp(&c.Grip, 0, 200)
	clamp(&c.GripMin, 0, 200)
	clamp(&c.Rate, 0, 40)
	clamp(&c.Kind, 0, 1)
	clamp(&c.DSForce, 0, 200)
	clamp(&c.DSShake, 0, 200)
	if (c.DSTouch < 0 || c.DSTouch > 5) && !spareKey(c.DSTouch) {
		c.DSTouch = 0
	}
	clamp(&c.Sense, 0, 3)
	if c.Light != 1 && c.Light != 3 {
		c.Light = 0
	}
	clamp(&c.LightMax, 1, 100)
	if c.Lang != "ru" && c.Lang != "en" {
		c.Lang = ""
	}
	clamp(&c.LightGap, 0, 300)
	clamp(&c.LightMs, 0, 8000)
	if c.Loop1 < 50 || c.Loop3 < c.Loop1+60 || c.Loop3 > 120000 {
		c.Loop1, c.Loop3 = 0, 0
	}
	clamp(&c.HapMax, 1, 100)
	clamp(&c.HapMin, 1, c.HapMax)
	clamp(&c.HapGain, 10, 500)
	clamp(&c.HapGate, 0, 50)
	clamp(&c.HapKick, 0, 100)
	for i := range c.Mix {
		m := &c.Mix[i]
		m.Quiet.fix()
		m.Strong.fix()
		clamp(&m.Answer, 0, 2)
		clamp(&m.StrongAt, 0, 255)
		clamp(&m.StrongMs, 50, 2000)
		if m.Strong.Mode == 0 {
			m.StrongAt = 0
		}
	}
	c.Soft.fix()
	for i := range c.Paddles {
		c.Paddles[i] &= 0xf7ff
	}
}

// interval: курок начинает эффект заново с каждой командой, поэтому на низкой
// частоте команды должны идти реже. Проверено: 50 → 10 в секунду, 200 → 20.
func (c *Config) interval(freq int) time.Duration {
	if c.Rate > 0 {
		return time.Second / time.Duration(c.Rate)
	}
	return time.Duration(min(max(5000/max(freq, 1), 50), 250)) * time.Millisecond
}

func source(src int, l, r byte) int {
	switch src {
	case 1:
		return int(l)
	case 2:
		return int(r)
	}
	return int(max(l, r))
}

// strength переводит вибрацию игры в силу курка.
func (c *Config) strength(coef, src int, l, r byte) int {
	v := source(src, l, r)
	if v == 0 || v <= c.Threshold || coef == 0 {
		return 0
	}
	x := c.Min + (c.Max-c.Min)*(v-c.Threshold)*coef/((255-c.Threshold)*100)
	return min(max(x, c.Min), c.Max)
}

// tone выбирает частоту курка: левый мотор гудит низко, правый дрожит мелко.
func (c *Config) tone(l, r byte) int {
	if !c.FreqAuto || l == 0 && r == 0 {
		return c.Freq
	}
	return c.FreqLow + (c.FreqHigh-c.FreqLow)*int(r)/(int(l)+int(r))
}

// motor переводит вибрацию игры в силу основного мотора и поднимает слабую вибрацию.
func (c *Config) motor(v byte) int {
	x := min(int(v)*c.Grip/100, 255)
	if x == 0 {
		return 0
	}
	return c.GripMin + (255-c.GripMin)*x/255
}

type Report struct {
	Buttons        uint16
	LT, RT         byte
	LX, LY, RX, RY int16
}

func axis(v byte) int16 {
	if v >= 0x7f {
		return int16((int(v) - 0x7f) * 32767 / 128)
	}
	return int16((int(v) - 0x7f) * 32768 / 127)
}

func flip(v int16) int16 {
	if v == -32768 {
		return 32767
	}
	return -v
}

// parse разбирает отчёт 04 FE (первый байт — номер отчёта) в состояние геймпада Xbox.
func parse(b []byte, paddles [4]uint16) (r Report, ok bool) {
	if len(b) < 25 || b[0] != 4 || b[1] != 0xfe {
		return r, false
	}
	for _, m := range []struct {
		i    int
		bit  byte
		mask uint16
	}{
		{9, 1, 0x0001}, {9, 4, 0x0002}, {9, 8, 0x0004}, {9, 2, 0x0008}, // крестовина
		{9, 0x10, 0x1000}, {9, 0x20, 0x2000}, {9, 0x40, 0x0020}, {9, 0x80, 0x4000}, // A B Back X
		{10, 1, 0x8000}, {10, 2, 0x0010}, {10, 4, 0x0100}, {10, 8, 0x0200}, {10, 0x40, 0x0040}, {10, 0x80, 0x0080}, // Y Start LB RB L3 R3
		{8, 8, 0x0400}, // Guide
		{7, 4, paddles[0]}, {7, 8, paddles[1]}, {7, 0x10, paddles[2]}, {7, 0x20, paddles[3]},
	} {
		if b[m.i]&m.bit != 0 {
			r.Buttons |= m.mask
		}
	}
	r.LX, r.LY = axis(b[17]), flip(axis(b[19]))
	r.RX, r.RY = axis(b[21]), flip(axis(b[22]))
	r.LT, r.RT = b[23], b[24]
	return r, true
}

// info разбирает ответ на запрос сведений (команда EC).
func info(b []byte) (id byte, fw [4]byte, ok bool) {
	if len(b) < 16 || b[0] != 4 || b[1] == 0xfe || b[15] != 0xec {
		return 0, fw, false
	}
	return b[3], [4]byte{b[10] >> 4, b[10] & 15, b[9] >> 4, b[9] & 15}, true
}

// effFrame: временный режим курка без номера отчёта.
func effFrame(side byte, x Effect) []byte {
	f := []byte{160, 1, 0, side, byte(x.Mode), byte(x.P[0]), byte(x.P[1]), byte(x.P[2]), byte(x.P[3]), byte(x.P[4])}
	return signed(f...)
}

// respond собирает эффект, которым курок отвечает на вибрацию игры.
func (c *Config) respond(m *Mix, level, gain, freq int) Effect {
	base, from := c.Start*gain/256, c.Stroke
	if m.Keep && (m.Quiet.Mode == 1 || m.Quiet.Mode == 2) && m.Quiet.P[1] > base {
		base, from = m.Quiet.P[1], m.Quiet.P[0]
	}
	if m.Answer == 1 {
		return Effect{1, [5]int{from, max(level, base)}}
	}
	return Effect{2, [5]int{from, base, level, freq}}
}

type channel struct {
	gain             int // доля силы по положению курка, 0–256
	want, peak, sent int
	tone, peakTone   int // частота сейчас и на пике
	sentTone         int
	last             time.Time
	again            bool      // ноль повторяем ещё раз на случай потери
	on               Effect    // постоянный эффект, который сейчас стоит на курке
	dyn              time.Time // когда курок последний раз отвечал на вибрацию
	hard             time.Time // до этого времени держим эффект сильного удара
	hit, held        bool      // был сильный удар; вибрация всё ещё сильная
	pos              byte
}

func (c *channel) set(v, tone int) {
	if v > 0 {
		c.tone = tone
	}
	if c.want = v; v >= c.peak {
		c.peak, c.peakTone = v, tone
	}
}

// pick — частота для силы, которую сейчас отправит due.
func (c *channel) pick() int {
	if c.peak > c.want {
		return c.peakTone
	}
	return c.tone
}

// due решает, пора ли слать. Короткий всплеск между командами не теряется: шлём его пик.
func (c *channel) due(now time.Time, every time.Duration) (int, bool) {
	gone := now.Sub(c.last)
	if gone < every {
		return 0, false
	}
	v := max(c.want, c.peak)
	if v > 0 && c.gain > 0 {
		v = max(v*c.gain/256, 1)
	} else {
		v = 0
	}
	d := v - c.sent
	if d < 0 {
		d = -d
	}
	// Сила та же, но звук заметно сменился.
	shift := c.pick() - c.sentTone
	if v != 0 && (shift >= 20 || shift <= -20) {
		return v, true
	}
	if d == 0 {
		c.peak = c.want
		// Ноль повторяем один раз на случай потери. Постоянно повторять нельзя: курок от команды щёлкает.
		if v == 0 && c.again && gone >= 3*every {
			return 0, true
		}
		return 0, false
	}
	// Мелкие колебания пропускаем, но через три интервала догоняем точное значение.
	if v != 0 && c.sent != 0 && d < max(8, c.sent/10) && gone < 3*every {
		c.peak = c.want
		return 0, false
	}
	return v, true
}

func (c *channel) done(v int, now time.Time) {
	c.again = v == 0 && c.sent != 0
	c.sentTone = c.pick()
	c.sent, c.last, c.peak, c.peakTone = v, now, c.want, c.tone
}

// Engine превращает вибрацию игры в очередь команд геймпаду.
type Engine struct {
	cfg      Config
	l, r     byte
	tr       [2]channel
	mo       [2]channel
	ds       [2]dsTrig
	hap      [2]byte
	lastTrig time.Time
	turn     int
}

func (e *Engine) vibe(l, r byte) {
	e.l, e.r = l, r
	f := e.cfg.tone(l, r)
	for i, k := range [2][2]int{{e.cfg.CoefL, e.cfg.SrcL}, {e.cfg.CoefR, e.cfg.SrcR}} {
		m, v := &e.cfg.Mix[i], e.cfg.strength(k[0], k[1], l, r)
		if m.Answer == 2 || e.cfg.Kind == 1 {
			v = 0
		}
		e.tr[i].set(v, f)
		e.tr[i].held = e.cfg.Kind == 0 && m.StrongAt > 0 && source(k[1], l, r) >= m.StrongAt
		e.tr[i].hit = e.tr[i].hit || e.tr[i].held
	}
	e.mo[0].set(max(e.cfg.motor(l), int(e.hap[0])), 0)
	e.mo[1].set(max(e.cfg.motor(r), int(e.hap[1])), 0)
}

// touch — вибрация, полученная из звука. Основные моторы берут сильнейшую из двух, курки её не видят.
func (e *Engine) touch(l, r byte) {
	e.hap = [2]byte{l, r}
	e.mo[0].set(max(e.cfg.motor(e.l), int(l)), 0)
	e.mo[1].set(max(e.cfg.motor(e.r), int(r)), 0)
}

// press учитывает положение курков: отпущенный курок не сопротивляется,
// а по мере нажатия сила нарастает, поэтому на входе нет ступеньки.
func (e *Engine) press(lt, rt byte) {
	for i, p := range [2]byte{lt, rt} {
		e.tr[i].pos = p
		g := 256
		if e.cfg.Ramp > 0 {
			const free = 6 // свободный ход в начале
			g = min(max(int(p)-free, 0)*256*100/((255-free)*e.cfg.Ramp), 256)
		}
		e.tr[i].gain = g
	}
}

// wait — сколько дать курку отработать прошлую команду. После тишины ждать почти нечего.
func (e *Engine) wait(i int) time.Duration {
	w := e.cfg.interval(e.tr[i].sentTone)
	if e.tr[i].sent <= 0 {
		w = min(w, 50*time.Millisecond)
	}
	return w
}

// reset готовит очередь для нового подключения: первым делом снимаем режим курков из профиля.
func (e *Engine) reset() {
	e.mo = [2]channel{{gain: 256}, {gain: 256}}
	e.tr = [2]channel{{sent: -1}, {sent: -1}}
	e.press(0, 0)
	e.vibe(0, 0)
}

func (e *Engine) tick(now time.Time) (out [][]byte) {
	a, b := &e.mo[0], &e.mo[1]
	every := 30 * time.Millisecond
	if e.hap != [2]byte{} {
		every = 20 * time.Millisecond // вибрация из звука меняется быстрее
	}
	vl, okl := a.due(now, every)
	vr, okr := b.due(now, every)
	if okl || okr {
		if !okl {
			vl = a.want
		}
		if !okr {
			vr = b.want
		}
		a.done(vl, now)
		b.done(vr, now)
		out = append(out, []byte{15, byte(vl), byte(vr)})
	}
	if now.Sub(e.lastTrig) < 15*time.Millisecond {
		return
	}
	for k := 0; k < 2; k++ {
		i := (e.turn + k) % 2
		if f := e.trigger(i, now); f != nil {
			e.lastTrig, e.turn = now, i+1
			return append(out, f)
		}
	}
	return
}

// trigger решает, какой эффект нужен курку сейчас, и отдаёт команду, если её пора слать.
// Курок умеет один эффект за раз, поэтому смесь собирается по времени: сильный удар важнее
// ответа на вибрацию, а тот важнее спокойного эффекта.
func (e *Engine) trigger(i int, now time.Time) []byte {
	c, m, side := &e.tr[i], &e.cfg.Mix[i], byte(i+1)
	if !e.cfg.On {
		// Триггеры выключены: снимаем только то, что поставили сами, режим из профиля не трогаем.
		if c.sent <= 0 && c.on == (Effect{}) {
			return nil
		}
		*c = channel{sent: -1, last: now}
		return effFrame(side, Effect{})
	}
	if c.hit {
		c.hard, c.hit = now.Add(time.Duration(m.StrongMs)*time.Millisecond), c.held
	}
	still, strong := m.Quiet, now.Before(c.hard)
	if strong {
		still = m.Strong
	}
	if e.cfg.Kind == 1 {
		still, strong = e.ds[i].at(c.pos, &e.cfg), false
	}
	gone := now.Sub(c.last)
	if still == (Effect{}) && !strong {
		// Спокойного эффекта нет, а на курке остался эффект удара или игры: снимаем его.
		if c.on != still && c.want == 0 && c.peak == 0 {
			if gone < e.wait(i) {
				return nil
			}
			c.on, c.sent, c.last, c.again = still, 0, now, true
			return effFrame(side, still)
		}
		v, ok := c.due(now, e.wait(i))
		if !ok {
			return nil
		}
		tone := c.pick()
		c.done(v, now)
		c.on = Effect{}
		if v == 0 {
			return effFrame(side, Effect{})
		}
		return effFrame(side, e.cfg.respond(m, v, c.gain, tone))
	}
	if !strong && max(c.want, c.peak) > 0 && c.gain > 0 {
		c.dyn = now
		if v, ok := c.due(now, e.wait(i)); ok && v > 0 {
			tone := c.pick()
			c.done(v, now)
			c.on = Effect{}
			return effFrame(side, e.cfg.respond(m, v, c.gain, tone))
		}
		return nil
	}
	// Между частыми толчками спокойный эффект не возвращаем, иначе курок дёргается.
	if !strong && c.sent > 0 && now.Sub(c.dyn) < 120*time.Millisecond || gone < e.wait(i) {
		return nil
	}
	// Постоянный эффект повторяем один раз, пока курок отпущен: повтор начинает его заново и щёлкает.
	again := c.on == still && c.sent == 0
	if again && (!c.again || gone < 400*time.Millisecond || c.pos > 6) {
		return nil
	}
	c.on, c.sent, c.last, c.again = still, 0, now, !again
	c.peak, c.peakTone = c.want, c.tone
	return effFrame(side, still)
}

// live: программе нужен геймпад в DInput и виртуальный Xbox.
func (c *Config) live() bool { return c.On || c.Soft.On }

// refresh заставляет отправить текущее состояние заново, например после смены настроек.
func (e *Engine) refresh() {
	for i := range e.tr {
		if e.cfg.On {
			e.tr[i].sent = -1
		}
		e.tr[i].hard, e.tr[i].hit = time.Time{}, false
	}
	e.vibe(e.l, e.r)
}
