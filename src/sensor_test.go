package main

import (
	"testing"
	"time"
)

func TestSensors(t *testing.T) {
	var s sensors
	b := unhex("04fe66000020000000000005014afd1c027f007f007f7f000000fcff002a0000")
	for k := range 100 {
		b[2] = byte(k)
		if s.look(b, time.Duration(k)*2*time.Millisecond) {
			t.Fatal("застывшие показания приняты за живые")
		}
	}
	if g, a := motion(still(b)); g != [3]float64{} || a[1] < 0.6 {
		t.Fatal(g, a)
	}
	if g, _ := motion(b); g[2] == 0 {
		t.Fatal("исходный отчёт испорчен")
	}
	b[13]++
	if !s.look(b, time.Second) || s.look(b, 2*time.Second) || s.asleep(2*time.Second) || !s.asleep(9*time.Second) {
		t.Fatal("живость")
	}
}

func TestWake(t *testing.T) {
	for want := -1; want <= 3; want++ {
		on, n := 0, 0
		var sent [][]byte
		m, err := wake(func(f []byte) error {
			sent = append(sent, f)
			switch {
			case f[0] == 0xEE && f[1] == 1:
				on = 1
			case f[0] == 0x10 && f[1] == 1:
				on = 2
			case f[0] == 0xE8 && f[2] == 1:
				on = 3
			default:
				on = -5
			}
			return nil
		}, func() int { return n }, func(d time.Duration) {
			if want == 0 || want > 0 && on == want {
				n += int(d / (2 * time.Millisecond))
			}
		}, func(string, ...any) {})
		if m != want || (err != nil) != (want < 0) {
			t.Fatal(want, m, err)
		}
		if want == 0 && len(sent) != 0 {
			t.Fatal("лишние команды")
		}
		if want == -1 && on != -5 {
			t.Fatal("не вернул как было", sent)
		}
	}
}
