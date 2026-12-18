package main

import "testing"

func rest() []byte {
	b := make([]byte, 32)
	b[0], b[1] = 4, 0xfe
	b[17], b[19], b[21], b[22] = 0x7f, 0x7f, 0x7f, 0x7f
	return b
}

func TestSoftKeys(t *testing.T) {
	c := Soft{On: true, Sens: 50, Gyro: 50}
	c.Keys[16] = SoftAct{actKey, 0x45, 1} // M1 → Ctrl+E
	c.Keys[4] = SoftAct{actMouse, 1, 0}
	var s softState
	b := rest()
	b[7], b[9] = 4, 0x10|0x20
	ev, r := s.step(&c, b, 0.002)
	if len(ev) != 3 || ev[0].Code != 4 && ev[0].Kind != actMouse || r[9] != 0x20 || r[7] != 0 || b[9] != 0x30 {
		t.Fatal(ev, r)
	}
	if ev, _ = s.step(&c, b, 0.002); len(ev) != 0 {
		t.Fatal("повтор", ev)
	}
	c.Keys[16] = SoftAct{} // сменили назначение, пока кнопка нажата
	ev, _ = s.step(&c, rest(), 0.002)
	up := 0
	for _, e := range ev {
		if !e.Down {
			up++
		}
	}
	if up != 3 {
		t.Fatal("залипло", ev)
	}
	// Стик как WASD, потом выключение: клавиши отпускаются.
	c.Left = 1
	b = rest()
	b[19], b[17] = 0, 255
	ev, r = s.step(&c, b, 0.002)
	if len(ev) != 2 || ev[0].Code != 'W' || ev[1].Code != 'D' || r[17] != 0x7f {
		t.Fatal(ev)
	}
	c.On = false
	if ev, r = s.step(&c, b, 0.002); len(ev) != 2 || ev[0].Down || r[17] != 255 {
		t.Fatal(ev)
	}
}

func TestSoftMouse(t *testing.T) {
	c := Soft{On: true, Sens: 50, Right: 3, Gyro: 50, Motion: 2, Hold: 12}
	var s softState
	b := rest()
	b[21] = 255
	dx := 0
	for range 500 {
		ev, _ := s.step(&c, b, 0.002)
		for _, e := range ev {
			dx += e.DX
		}
	}
	if dx < 800 || dx > 1000 {
		t.Fatal(dx)
	}
	b = rest()
	b[18], b[20] = 200, 0
	if ev, _ := s.step(&c, b, 0.002); len(ev) != 0 {
		t.Fatal("кнопка не нажата", ev)
	}
	b[23] = 200
	dx = 0
	for range 100 {
		ev, _ := s.step(&c, b, 0.01)
		for _, e := range ev {
			dx += e.DX
		}
	}
	if dx > -1000 || dx < -2000 {
		t.Fatal(dx)
	}
}
