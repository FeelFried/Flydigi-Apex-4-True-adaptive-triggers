package main

import "testing"

func TestKeyFinder(t *testing.T) {
	f := &keyFinder{}
	b := rest()
	b[8] = 0x10 // бит горит всегда: это не нажатие
	if f.look(b) {
		t.Fatal("рано")
	}
	b[8] |= 8
	b[7], b[9], b[10] = 0x3c, 0xff, 0xff // Home, M1–M4 и обычные кнопки не подходят
	if f.look(b); f.code != 0 {
		t.Fatalf("%x", f.code)
	}
	b[8] |= 1
	if f.look(b) || f.code != 0x801 {
		t.Fatalf("%x", f.code)
	}
	if b[8] &^= 1; !f.look(b) {
		t.Fatal("отпускание не замечено")
	}
}

func TestTouchSpare(t *testing.T) {
	for v, want := range map[int]int{0x801: 0x801, 0x740: 0x740, 0x808: 0, 0x704: 0, 0x803: 0, 0x901: 0, 5: 5, 6: 0, -1: 0, 1 << 30: 0} {
		c := defaults
		if c.DSTouch = v; true {
			c.fix()
		}
		if c.DSTouch != want {
			t.Fatalf("%x → %x", v, c.DSTouch)
		}
	}
	b := rest()
	if dsFrame(0, b, [4]uint16{}, 0x801)[16] != 0 {
		t.Fatal("нажато само")
	}
	b[8] = 1
	if dsFrame(0, b, [4]uint16{}, 0x801)[16] != 2 {
		t.Fatal("тачпад не нажался")
	}
	if p := parseProfile(image()); p == nil || dsFrame(0, p.apply(b, 0), [4]uint16{}, 0x801)[16] != 2 {
		t.Fatal("профиль съел кнопку")
	}
}
