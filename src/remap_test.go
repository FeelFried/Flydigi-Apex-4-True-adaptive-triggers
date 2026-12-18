package main

import (
	"testing"
	"time"
)

func image() []byte {
	b := make([]byte, 790)
	b[0], b[1], b[2] = 0, 3, 0x4c
	for i := range 32 {
		copy(b[cfgKey+i*3:], []byte{255, 1, 0})
	}
	for s := range 2 {
		copy(b[cfgJoy+s*7:], []byte{0, 0, 64, 64, 127, 127, 127})
		copy(b[cfgTrg+s*7:], []byte{0, 0, 0, 0, 255, 255, 255})
	}
	return b
}

func btn(ks ...int) []byte {
	b := rest()
	for _, k := range ks {
		if s := softBits[k]; s[1] == 0 {
			b[s[0]] = 200
		} else {
			b[s[0]] |= s[1]
		}
	}
	return b
}

func TestRemap(t *testing.T) {
	c := image()
	set := func(i int, v ...byte) { copy(c[cfgKey+i*3:], v) }
	p := parseProfile(c)
	if p == nil {
		t.Fatal("профиль не разобран")
	}
	all := btn(0, 4, 7, 12, 15, 16, 19)
	all[17], all[22] = 3, 250
	if got := p.apply(all, 0); string(got) != string(all) {
		t.Fatalf("пустой профиль меняет отчёт\n%x\n%x", got, all)
	}
	set(4, 5, 1, 0)   // A → B
	set(5, 4, 1, 0)   // B → A
	set(7, 254, 0, 0) // X выключена
	set(18, 14, 1, 0) // M1 → L3
	set(19, 12, 1, 0) // M2 → LT
	set(13, 8, 1, 0)  // RT → Y
	set(8, 8, 1, 10)  // Y — турбо 10 в секунду
	p = parseProfile(c)
	has := func(b []byte, want ...int) {
		t.Helper()
		var m uint32
		for _, k := range want {
			m |= 1 << k
		}
		if g := keys(b); g != m {
			t.Fatalf("%b вместо %b", g, m)
		}
	}
	has(p.apply(btn(4), 0), 5)
	has(p.apply(btn(4, 5), 0), 4, 5)
	has(p.apply(btn(7), 0))
	has(p.apply(btn(16), 0), 14)
	has(p.apply(btn(17), 0), 12)
	has(p.apply(btn(13), 0), 8)
	has(p.apply(btn(18), 0), 18) // свободная M3 остаётся программе
	p.apply(btn(), 0)
	has(p.apply(btn(8), time.Second), 8)
	has(p.apply(btn(8), time.Second+60*time.Millisecond))
	has(p.apply(btn(8), time.Second+110*time.Millisecond), 8)
	has(p.apply(btn(), time.Second+120*time.Millisecond))
}

func TestRemapMacro(t *testing.T) {
	c := image()
	copy(c[cfgKey+19*3:], []byte{32, 0, 0})
	a := c[cfgMac:]
	a[0], a[1] = 1, 0
	// M2: A на 0–50 мс, B на 100–150 мс.
	copy(a[6:], []byte{19, 4, 0, 1, 0, 0, 4, 1, 5, 0, 4, 0, 10, 0, 5, 1, 15, 0, 5, 0})
	run := func(how byte, hold time.Duration, at time.Duration) uint32 {
		a[9] = how
		p := parseProfile(c)
		var last []byte
		for n := time.Duration(0); n <= at; n += 5 * time.Millisecond {
			in := btn()
			if n < hold {
				in = btn(17)
			}
			last = p.apply(in, n+time.Second)
		}
		return keys(last)
	}
	ms := time.Millisecond
	for _, x := range []struct {
		how      byte
		hold, at time.Duration
		want     uint32
	}{{1, 10 * ms, 20 * ms, 1 << 4}, {1, 10 * ms, 70 * ms, 0}, {1, 10 * ms, 120 * ms, 1 << 5}, {1, 500 * ms, 300 * ms, 0},
		{2, 10 * ms, 320 * ms, 1 << 4}, {3, 10 * ms, 120 * ms, 0}, {3, 900 * ms, 420 * ms, 1 << 5}} {
		if g := run(x.how, x.hold, x.at); g != x.want {
			t.Errorf("%+v: %b", x, g)
		}
	}
}

func TestRemapCurve(t *testing.T) {
	c := image()
	copy(c[cfgJoy:], []byte{3, 20, 64, 32, 110, 127, 127})
	copy(c[cfgTrg:], []byte{0, 50, 50, 0, 200, 255, 200})
	p := parseProfile(c)
	b := rest()
	at := func(x, y byte) (byte, byte) { b[17], b[19] = x, y; o := p.apply(b, 0); return o[17], o[19] }
	if x, y := at(140, 127); x != 127 || y != 127 {
		t.Fatal("мёртвая зона", x, y)
	}
	if x, _ := at(127+64, 127); x != 127+32 {
		t.Fatal("точка кривой", x)
	}
	if x, y := at(240, 127); x < 253 || y != 127 {
		t.Fatal("край", x, y)
	}
	if x, _ := at(0, 127); x != 0 {
		t.Fatal("край", x)
	}
	for _, v := range [][2]byte{{40, 0}, {125, 127}, {220, 255}} {
		b[23] = v[0]
		if g := p.apply(b, 0)[23]; g != v[1] {
			t.Fatal("ход курка", v, g)
		}
	}
	if parseProfile(c[:300]) != nil || parseProfile(nil) != nil {
		t.Fatal("обрезанный профиль")
	}
}

// Настоящий профиль с геймпада: M1 → R3, M2 → L3, M3 → A, M4 → X, остальное без изменений.
func TestRemapReal(t *testing.T) {
	p := parseProfile(unhex("00034c200428a00000ff000000ff0100ff0100ff0100ff0100ff0100ff0100ff0100ff0100ff0100ff0100ff0100ff0100ff0100ff0100ff0100ff01000e01000f01000f01000e0100040100070100ff0100ff0100ff0100ff0100ff0100ff0100ff0100ff0100ff0100ff0100000040407f7f7f000040407f7f7f00000000ffffff00000000ffffff0015000004040100000000ff640000ff6401011e5005013200ff287805003200011e5005013200ff287805003200000000000a3a0001000000000000000000000000000000000a32000100000000000000000000000000000505ffffff000000000000ffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffff4d00610069006e000000000000000000ffffffff"))
	if p == nil {
		t.Fatal("не разобран")
	}
	for in, want := range map[int]int{16: 15, 17: 14, 18: 4, 19: 7, 0: 0, 4: 4, 12: 12, 15: 15} {
		if g := keys(p.apply(btn(in), 0)); g != 1<<want {
			t.Errorf("%d: %b", in, g)
		}
	}
	if !p.stick[0].plain() || !p.stick[1].plain() {
		t.Log("стики", p.stick)
	}
	t.Logf("%+v %+v", p.stick, p.stroke)
}

// Если прошивка сама выполняет назначения, программа должна отойти в сторону.
func TestRemapOwn(t *testing.T) {
	c := image()
	copy(c[cfgKey+18*3:], []byte{4, 1, 0}) // M1 → A
	copy(c[cfgKey+4*3:], []byte{5, 1, 0})  // A → B
	for _, own := range []bool{true, false} {
		p, now := parseProfile(c), time.Duration(0)
		for range 5 {
			in := btn(16)
			if own {
				in = btn(16, 4)
			}
			p.apply(in, now)
			p.apply(in, now+40*time.Millisecond)
			p.apply(btn(), now+80*time.Millisecond)
			now += time.Second
		}
		if p.Own != own {
			t.Fatal(own)
		}
	}
}
