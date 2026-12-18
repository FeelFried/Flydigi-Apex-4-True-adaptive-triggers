package main

import (
	"testing"
	"time"
)

func dsReport(flag0, flag2 byte) []byte {
	b := make([]byte, 48)
	b[0], b[1], b[39] = 2, flag0, flag2
	return b
}

func TestParseDS(t *testing.T) {
	// Игры ставят разные сочетания флагов; моторы должны работать при любом из них.
	for _, f := range [][2]byte{{1, 0}, {2, 0}, {3, 0}, {0xff, 0}, {0x0f, 0}, {0x0c, 4}} {
		b := dsReport(f[0], f[1])
		b[3], b[4] = 10, 200
		if o, ok := parseDS(b); !ok || !o.Motors || o.L != 200 || o.R != 10 {
			t.Fatal(f, o)
		}
	}
	b := dsReport(0x0c, 0)
	b[11], b[22] = 0x21, 0x25
	o, _ := parseDS(b)
	if o.Motors || o.Trig[1][0] != 0x21 || o.Trig[0][0] != 0x25 {
		t.Fatal(o)
	}
	if o, _ := parseDS(dsReport(4, 0)); o.Trig[0] != nil || o.Trig[1] == nil {
		t.Fatal("чужой курок")
	}
}

func TestDSEffects(t *testing.T) {
	c := defaults
	at := func(pos byte, fx ...byte) Effect {
		var d dsTrig
		copy(d.fx[:], fx)
		return d.at(pos, &c)
	}
	for _, x := range []struct {
		got, want Effect
	}{
		{at(0, 5), Effect{}},
		{at(0, 1, 40, 100), Effect{1, [5]int{40, 100}}},
		{at(0, 2, 60, 110, 200), Effect{3, [5]int{60, 50, 200}}},
		{at(0, 6, 40, 120, 30), Effect{2, [5]int{30, 1, 120, 40}}},
		{at(0, 6, 0, 120, 30), Effect{}},
		// Спуск: зоны 2 и 5, сила 8 из 8.
		{at(0, 0x25, 0x24, 0, 7), Effect{3, [5]int{51, 77, 255}}},
		// Сопротивление с зоны 4 до конца, сила 1 и потом 8.
		{at(0, 0x21, 0xf0, 0x03, 0, 0x80, 0xff, 0x3f), Effect{1, [5]int{102, 31}}},
		// Дрожь по всему ходу, 35 Гц.
		{at(0, 0x26, 0xff, 0x03, 0xff, 0xff, 0xff, 0x3f, 0, 0, 35), Effect{2, [5]int{0, 1, 255, 35}}},
	} {
		if x.got != x.want {
			t.Errorf("%+v вместо %+v", x.got, x.want)
		}
	}
	// Сила меняется по зонам, на границе не дрожит, после участка курок свободен.
	var d dsTrig
	copy(d.fx[:], []byte{0x21, 0x0c, 0, 0x00 | 1<<6, 7 << 1, 0, 0}) // зона 2 — сила 2, зона 3 — сила 8
	a, b := d.at(60, &c), d.at(90, &c)
	if a.P[0] != 51 || b.P[0] != 51 || a.P[1] != 63 || b.P[1] != 255 {
		t.Fatal(a, b)
	}
	if x := d.at(75, &c); x != b {
		t.Fatal("дрожит на границе", x)
	}
	if x := d.at(200, &c); x != (Effect{}) {
		t.Fatal(x)
	}
	c.DSForce = 50
	if x := at(0, 1, 40, 100); x.P[1] != 50 {
		t.Fatal(x)
	}
}

func TestDSEngine(t *testing.T) {
	e := engine()
	e.cfg.Kind = 1
	e.refresh()
	now := time.Now()
	full := func(int) byte { return 200 }
	count := func(ms int) (out []Effect, motors int) {
		for k := 0; k < ms; k += 5 {
			now = now.Add(5 * time.Millisecond)
			e.press(full(0), 0)
			for _, f := range e.tick(now) {
				if f[0] == 15 && f[1] > 0 {
					motors++
				}
				if f[0] == 160 && f[3] == 1 {
					out = append(out, Effect{int(f[4]), [5]int{int(f[5]), int(f[6]), int(f[7]), int(f[8]), int(f[9])}})
				}
			}
		}
		return
	}
	count(500)
	e.ds[0].fx = [11]byte{1, 40, 100}
	e.vibe(200, 0)
	out, m := count(5000)
	if len(out) != 1 || out[0] != (Effect{1, [5]int{40, 100}}) || m == 0 {
		t.Fatal("вибрация не должна менять курок, а моторы должны работать", out, m)
	}
	e.ds[0].fx = [11]byte{5}
	if out, _ = count(300); len(out) < 1 || out[0] != (Effect{}) {
		t.Fatal("эффект не снялся сразу", out)
	}
}

func TestStrongReleases(t *testing.T) {
	e := engine()
	e.cfg.Mix[0] = Mix{Answer: 2, Strong: Effect{4, [5]int{80, 255}}, StrongAt: 200, StrongMs: 200}
	e.refresh()
	out := trace(e, time.Now(), 2000, func(k int) byte {
		if k > 500 && k < 600 {
			return 255
		}
		return 0
	}, func(int) byte { return 255 })
	last := out[len(out)-1]
	for _, o := range out {
		if o.e.Mode == 4 && o.at > 900 {
			t.Fatal(out)
		}
	}
	if last.e != (Effect{}) || last.at > 1200 {
		t.Fatal("упор не снялся", out)
	}
}

func TestDSFrame(t *testing.T) {
	b := rest()
	b[17], b[19], b[21], b[22], b[23], b[24] = 1, 2, 3, 4, 5, 0
	b[9] = 1 | 2 | 0x10 | 0x40 // вверх-вправо, A, Select
	b[10], b[8], b[7] = 2|8, 8, 0x10
	b[18], b[20] = 0xe8, 0x03
	f := dsFrame(7, b, [4]uint16{}, 3)
	if len(f) != 32 || f[0] != 32 || f[4] != 7 || f[8] != 1 || f[11] != 4 || f[12] != 5 {
		t.Fatal(f)
	}
	if f[14] != 1|0x20 || f[15] != 2|4|0x10|0x20 || f[16] != 1|2 {
		t.Fatalf("%x", f[14:17])
	}
	if y := int16(uint16(f[19]) | uint16(f[20])<<8); y < 6300 || y > 6450 {
		t.Fatal(y)
	}
	if f = dsFrame(7, b, [4]uint16{}, 5); f[15]&0x10 != 0 || f[16]&2 == 0 {
		t.Fatal("Select вместо тачпада")
	}
}
