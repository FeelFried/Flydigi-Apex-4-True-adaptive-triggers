package main

import (
	"math"
	"testing"
	"time"
)

func run(e *Engine, ms int, src func(int) (byte, byte)) (tr [2][]int, at [2][]int, total int) {
	t0 := time.Now()
	for t := 0; t < ms; t += 5 {
		e.vibe(src(t))
		for _, f := range e.tick(t0.Add(time.Duration(t) * time.Millisecond)) {
			total++
			if f[0] == 160 {
				i := f[3] - 1
				tr[i] = append(tr[i], int(f[7]))
				at[i] = append(at[i], t)
			}
		}
	}
	return
}

func TestWaveRate(t *testing.T) {
	for _, c := range []struct{ freq, gap int }{{50, 100}, {200, 50}} {
		e := engine()
		e.cfg.Freq, e.cfg.FreqAuto = c.freq, false
		tr, at, total := run(e, 6000, func(t int) (byte, byte) {
			v := byte(127.5 - 127.5*math.Cos(float64(t)/3000*2*math.Pi))
			return v, v
		})
		for i := range tr {
			top := 0
			for k := range at[i] {
				top = max(top, tr[i][k])
				if k > 0 && at[i][k]-at[i][k-1] < c.gap {
					t.Fatalf("частота %d: интервал %d мс", c.freq, at[i][k]-at[i][k-1])
				}
			}
			if top < 190 || len(tr[i]) < 15 {
				t.Fatal("волна", top, len(tr[i]))
			}
		}
		if total > 6*75 {
			t.Fatal("слишком много команд", total)
		}
	}
}

func TestPulses(t *testing.T) {
	// Удар 20 мс между командами не теряется, и после него всегда приходит ноль.
	e := engine()
	tr, at, _ := run(e, 1500, func(t int) (byte, byte) {
		if t >= 100 && t < 120 || t >= 130 && t < 150 {
			return 255, 255
		}
		return 0, 0
	})
	for i := range tr {
		if tr[i][0] == 0 { // плановый сброс до первого удара
			tr[i], at[i] = tr[i][1:], at[i][1:]
		}
		n := len(tr[i])
		if at[i][0] > 120 || tr[i][0] != 200 || tr[i][n-1] != 0 || tr[i][n-2] != 0 || n > 7 {
			t.Fatal(tr[i], at[i])
		}
	}
}

func TestSteady(t *testing.T) {
	e := engine()
	tr, _, total := run(e, 3000, func(t int) (byte, byte) { return 128 + byte(t/5%4), 0 })
	if len(tr[0]) > 22 || total > 140 {
		t.Fatal("мелкая рябь не должна забивать канал", len(tr[0]), total)
	}
}

func TestStrength(t *testing.T) {
	c := defaults
	if c.strength(100, 0, 10, 0) != 0 || c.strength(100, 0, 255, 0) != 200 || c.strength(100, 2, 255, 0) != 0 || c.strength(0, 0, 255, 255) != 0 || c.strength(300, 0, 120, 0) != 200 {
		t.Fatal("сила")
	}
	if a, b := c.strength(50, 0, 255, 0), c.strength(100, 0, 255, 0); a >= b || c.strength(100, 1, 60, 255) >= c.strength(100, 2, 60, 255) {
		t.Fatal("коэффициент")
	}
	x := Config{Freq: 0, Max: 999, Min: 500, Rate: 99}
	x.fix()
	if x.Freq != 1 || x.Max != 255 || x.Min != 255 || x.Rate != 40 {
		t.Fatal(x)
	}
}

func TestFrame(t *testing.T) {
	c := Config{Freq: 50, Start: 1, Stroke: 1, Max: 255}
	want := []byte{160, 1, 0, 1, 2, 1, 1, 20, 50, 0, 241} // тот же кадр прошёл на настоящем геймпаде
	for i, v := range effFrame(1, c.respond(&Mix{}, 20, 256, 50)) {
		if v != want[i] {
			t.Fatal(i)
		}
	}
	if f := effFrame(2, Effect{}); f[4] != 0 || f[10] != 168 {
		t.Fatal(f)
	}
}

func TestParse(t *testing.T) {
	b := make([]byte, 32)
	b[0], b[1] = 4, 0xfe
	b[17], b[19], b[21], b[22] = 0x7f, 0x7f, 0x7f, 0x7f
	if r, ok := parse(b, [4]uint16{}); !ok || r != (Report{}) {
		t.Fatal("покой", r)
	}
	b[9], b[10], b[8], b[7] = 1|2|0x10, 0x80|4, 8, 0x20
	b[17], b[19], b[21], b[22], b[23], b[24] = 0, 0, 255, 255, 200, 9
	r, _ := parse(b, [4]uint16{0, 0, 0, 0x2000})
	if r.Buttons != 1|8|0x1000|0x80|0x100|0x400|0x2000 || r.LX != -32768 || r.LY != 32767 || r.RX != 32767 || r.RY != -32767 || r.LT != 200 || r.RT != 9 {
		t.Fatalf("%+v", r)
	}
	b[1], b[3], b[9], b[10], b[15] = 0, 84, 0x12, 0x68, 0xec
	if id, fw, ok := info(b); !ok || id != 84 || fw != [4]byte{6, 8, 1, 2} {
		t.Fatal(id, fw)
	}
}

func TestMotor(t *testing.T) {
	c := defaults
	if c.motor(0) != 0 || c.motor(255) != 255 || c.motor(1) != 60 || c.motor(128) <= 128 {
		t.Fatal("моторы")
	}
	if c.Grip = 0; c.motor(255) != 0 {
		t.Fatal("выключены")
	}
	c = Config{Grip: 200}
	if c.motor(64) != 128 || c.motor(200) != 255 {
		t.Fatal("усиление")
	}
}

func TestTone(t *testing.T) {
	c := defaults
	if c.tone(255, 0) != 90 || c.tone(0, 9) != 220 || c.tone(100, 100) != 155 || c.tone(0, 0) != 200 {
		t.Fatal("частота")
	}
	// Гул, потом дрожь той же силы: сила не меняется, частота должна смениться один раз.
	e := engine()
	t0, got := time.Now(), []byte{}
	for ms := 0; ms < 2000; ms += 5 {
		if ms < 1000 {
			e.vibe(200, 0)
		} else {
			e.vibe(0, 200)
		}
		for _, f := range e.tick(t0.Add(time.Duration(ms) * time.Millisecond)) {
			if f[0] == 160 && f[3] == 1 {
				got = append(got, f[8])
			}
		}
	}
	if len(got) != 2 || got[0] != 90 || got[1] != 220 {
		t.Fatal(got)
	}
	// Короткий удар левого мотора уходит со своей частотой, даже если уже сменился.
	e = engine()
	e.vibe(0, 60)
	e.tick(t0)
	e.vibe(255, 0)
	e.vibe(0, 60)
	var f []byte
	for _, x := range e.tick(t0.Add(300 * time.Millisecond)) {
		if x[0] == 160 {
			f = x
		}
	}
	if f == nil || f[7] != 200 || f[8] != 90 {
		t.Fatal(f)
	}
	x := Config{FreqLow: 200, FreqHigh: 100}
	if x.fix(); x.FreqHigh != 200 {
		t.Fatal("границы")
	}
}

// engine — готовая очередь с полностью нажатыми курками и уже отправленным сбросом.
func engine() *Engine {
	e := &Engine{cfg: defaults}
	e.reset()
	for i := 0; i < 20; i++ {
		e.tick(time.Now().Add(time.Duration(i*50-5000) * time.Millisecond))
	}
	e.press(255, 255)
	return e
}

func TestPress(t *testing.T) {
	e := &Engine{cfg: defaults}
	e.reset()
	t0 := time.Now()
	first := e.tick(t0)
	if f := first[len(first)-1]; f[0] != 160 || f[4] != 0 {
		t.Fatal("при подключении сначала сброс режима", first)
	}
	// Игра вибрирует, курок отпущен: команд с силой быть не должно.
	n := t0
	level := func(p byte, ms int) int {
		v := -1
		for k := 0; k < ms; k += 5 {
			n = n.Add(5 * time.Millisecond)
			e.press(p, 0)
			for _, f := range e.tick(n) {
				if f[0] == 160 && f[3] == 1 {
					v = int(f[7])
				} else if f[0] == 160 && f[7] != 0 && e.cfg.Ramp > 0 {
					t.Fatal("правый курок отпущен", f)
				}
			}
		}
		return v
	}
	e.vibe(255, 255)
	if v := level(3, 500); v > 0 {
		t.Fatal("отпущенный курок сопротивляется", v)
	}
	a, b, c := level(20, 300), level(60, 300), level(120, 300)
	if a < 1 || a > 45 || b <= a || c != 200 {
		t.Fatal("нарастание", a, b, c)
	}
	if v := level(0, 100); v != 0 {
		t.Fatal("отпустили, а сила осталась", v)
	}
	if e.cfg.Ramp = 0; level(0, 300) != 200 {
		t.Fatal("без мягкого входа сила полная сразу")
	}
}

// trace прогоняет вибрацию и возвращает команды левого курка.
func trace(e *Engine, t0 time.Time, ms int, src func(int) byte, pos func(int) byte) (out []struct {
	at int
	e  Effect
}) {
	last := byte(0)
	for k := 0; k < ms; k += 5 {
		if v := src(k); v != last || k == 0 {
			e.vibe(v, 0)
			last = v
		}
		e.press(pos(k), 0)
		for _, f := range e.tick(t0.Add(time.Duration(k) * time.Millisecond)) {
			if f[0] == 160 && f[3] == 1 {
				x := Effect{Mode: int(f[4])}
				for i := range x.P {
					x.P[i] = int(f[5+i])
				}
				out = append(out, struct {
					at int
					e  Effect
				}{k, x})
			}
		}
	}
	return
}

func TestMix(t *testing.T) {
	race, stop := Effect{1, [5]int{20, 60}}, Effect{4, [5]int{90, 255}}
	e := engine()
	e.cfg.Mix[0] = Mix{Quiet: race, Keep: true, Strong: stop, StrongAt: 240, StrongMs: 200}
	e.refresh()
	full := func(int) byte { return 255 }
	// Тихо, вибрация, удар, снова вибрация, тихо.
	out := trace(e, time.Now(), 4000, func(k int) byte {
		switch {
		case k < 1000 || k >= 3000:
			return 0
		case k >= 2000 && k < 2050:
			return 255
		}
		return 120
	}, full)
	var seq []int
	for _, o := range out {
		if len(seq) == 0 || seq[len(seq)-1] != o.e.Mode {
			seq = append(seq, o.e.Mode)
		}
		switch o.e.Mode {
		case 1:
			if o.e != race {
				t.Fatal(o)
			}
		case 2: // сопротивление гонки остаётся под вибрацией
			if o.e.P[0] != 20 || o.e.P[1] != 60 || o.e.P[2] < 50 {
				t.Fatal(o)
			}
		case 4:
			if o.e != stop || o.at < 2000 || o.at > 2100 {
				t.Fatal(o)
			}
		}
	}
	if len(seq) != 5 || seq[0] != 1 || seq[1] != 2 || seq[2] != 4 || seq[3] != 2 || seq[4] != 1 {
		t.Fatal(seq)
	}
	if len(out) > 14 {
		t.Fatal("лишние команды: каждая начинает эффект заново", len(out), out)
	}
	// Частая дробь не должна возвращать спокойный эффект между ударами.
	out = trace(e, time.Now().Add(5*time.Second), 1000, func(k int) byte {
		if k%100 < 50 {
			return 150
		}
		return 0
	}, full)
	for _, o := range out[1:] {
		if o.e.Mode != 2 {
			t.Fatal("дёргается", o)
		}
	}
	// Без ответа на вибрацию спокойный эффект просто стоит.
	e.cfg.Mix[0] = Mix{Quiet: race, Answer: 2}
	e.refresh()
	out = trace(e, time.Now().Add(9*time.Second), 5000, func(k int) byte { return byte(k / 20) }, full)
	if len(out) != 1 || out[0].e != race {
		t.Fatal(out)
	}
	// Сопротивление вместо дрожи, сильнее при сильной вибрации.
	e.cfg.Mix[0] = Mix{Answer: 1}
	e.refresh()
	out = trace(e, time.Now().Add(20*time.Second), 600, func(k int) byte { return 200 }, full)
	if o := out[len(out)-1].e; o.Mode != 1 || o.P[1] < 120 || o.P[2] != 0 {
		t.Fatal(out)
	}
	// Отпущенный курок получает эффект ещё один раз на случай потери, и только.
	e.cfg.Mix[0] = Mix{Quiet: race}
	e.refresh()
	out = trace(e, time.Now().Add(30*time.Second), 7000, func(int) byte { return 0 }, func(int) byte { return 0 })
	if len(out) != 2 {
		t.Fatal(len(out))
	}
	x := Config{Mix: [2]Mix{{Quiet: Effect{9, [5]int{1}}, StrongAt: 5}}}
	if x.fix(); x.Mix[0].Quiet != (Effect{}) || x.Mix[0].StrongAt != 0 || x.Mix[0].StrongMs != 50 {
		t.Fatal(x.Mix)
	}
}

func TestOff(t *testing.T) {
	e := engine()
	now := time.Now()
	trace(e, now, 300, func(int) byte { return 200 }, func(int) byte { return 255 })
	e.cfg.On = false
	e.refresh()
	out := trace(e, now.Add(time.Second), 9000, func(int) byte { return 200 }, func(int) byte { return 255 })
	if len(out) != 1 || out[0].e != (Effect{}) {
		t.Fatal(out)
	}
	// Запуск с выключенными триггерами: режим из профиля остаётся, моторы работают.
	e = &Engine{cfg: defaults}
	e.cfg.On = false
	e.reset()
	e.vibe(200, 200)
	n := 0
	for k := 0; k < 4000; k += 5 {
		for _, f := range e.tick(now.Add(time.Duration(k) * time.Millisecond)) {
			if f[0] == 160 {
				t.Fatal(f)
			}
			n++
		}
	}
	if n == 0 {
		t.Fatal("моторы молчат")
	}
}
