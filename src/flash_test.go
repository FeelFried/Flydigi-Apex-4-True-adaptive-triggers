package main

import (
	"bytes"
	"math/rand"
	"slices"
	"testing"
	"time"
)

func TestRhythm(t *testing.T) {
	ms := func(d time.Duration) int { return int(d / time.Millisecond) }
	feed := func(dur, jitter int, c func(ms int) [3]byte) (loopLook, bool) {
		var p painter
		rnd := rand.New(rand.NewSource(1))
		for at := 0; at < dur; at += 8 + rnd.Intn(jitter+1) {
			p.ask(c(at), time.Duration(at+5000)*time.Millisecond)
		}
		return rhythm(p.seen, time.Duration(dur+5000)*time.Millisecond)
	}
	two := func(half int, a, b [3]byte) func(int) [3]byte {
		return func(at int) [3]byte {
			if at/half%2 == 0 {
				return a
			}
			return b
		}
	}
	red, blue := [3]byte{255, 0, 0}, [3]byte{0, 0, 255}
	for _, half := range []int{120, 250, 400, 700, 1200} {
		l, ok := feed(8000, 16, two(half, red, blue))
		if d := ms(l.turn) - 2*half; !ok || d > 40 || d < -40 {
			t.Fatal(half, l, ok)
		}
		want := police()
		want.turn = l.turn
		if !l.like(want) {
			t.Fatal("цвета", l)
		}
	}
	if l, ok := feed(6000, 16, two(300, red, [3]byte{})); !ok || ms(l.turn) < 560 || ms(l.turn) > 640 {
		t.Fatal("красный с погасанием", l, ok)
	}
	wheel := func(at int) [3]byte { // радуга за 5 секунд
		x := at % 5000 * 765 / 5000
		switch {
		case x < 255:
			return [3]byte{byte(255 - x), byte(x), 0}
		case x < 510:
			return [3]byte{0, byte(510 - x), byte(x - 255)}
		}
		return [3]byte{byte(x - 510), 0, byte(765 - x)}
	}
	if l, ok := feed(12500, 4, wheel); !ok || ms(l.turn) < 4800 || ms(l.turn) > 5200 {
		t.Fatal("радуга", l, ok)
	}
	rnd := rand.New(rand.NewSource(2))
	hold, left := red, 0
	for name, f := range map[string]func(int) [3]byte{
		"ровный": func(int) [3]byte { return red },
		"одна смена": func(at int) [3]byte {
			if at < 4000 {
				return red
			}
			return blue
		},
		"случайные цвета": func(at int) [3]byte {
			if at >= left {
				hold, left = [3]byte{byte(rnd.Intn(256)), byte(rnd.Intn(256)), byte(rnd.Intn(256))}, at+150+rnd.Intn(900)
			}
			return hold
		},
		"мигание кончилось": func(at int) [3]byte {
			if at > 6500 {
				return red
			}
			return two(250, red, blue)(at)
		},
	} {
		left = 0
		if l, ok := feed(8000, 16, f); ok {
			t.Fatal(name, l)
		}
	}
}

func TestLooped(t *testing.T) {
	R, B, O := [3]byte{255, 0, 0}, [3]byte{0, 0, 255}, [3]byte{}
	flash := police()
	if got := blink(flash.runs(), 10); !slices.Equal(got, [][3]byte{R, R, R, R, O, B, B, B, B, O}) {
		t.Fatal(got)
	}
	if got := blink(flash.runs(), 4); !slices.Equal(got, [][3]byte{R, O, B, O}) || blink(flash.runs(), 3) != nil {
		t.Fatal(got)
	}
	off := flash // красный с погасанием: чёрный уже есть, лишний не нужен
	for i := range off.units {
		if off.units[i] == B {
			off.units[i] = O
		}
	}
	if got := blink(off.runs(), 4); !slices.Equal(got, [][3]byte{R, R, O, O}) {
		t.Fatal(got)
	}
	edge := flash // цвет, пойманный на смене, в мигалку не попадает
	edge.units[turns/2] = [3]byte{128, 0, 128}
	if len(edge.runs()) != 2 {
		t.Fatal(edge.runs())
	}
	var wheel loopLook
	for i := range wheel.units {
		wheel.units[i] = [3]byte{byte(i * 255 / turns), byte(255 - i*255/turns), 90}
	}
	if wheel.runs() != nil {
		t.Fatal("радуга принята за мигалку", wheel.runs())
	}
	// Замеры: 1250 и 3750 — единица на каждый цвет, 700 и 2100 — на весь круг.
	for _, cal := range [][2]int{{1250, 3750}, {700, 2100}} {
		for _, l := range []loopLook{flash, off, wheel} {
			for turn := 500; turn < 6000; turn += 50 {
				l.turn = time.Duration(turn) * time.Millisecond
				q, u := plan(l, cal[0], cal[1])
				laps := 1
				for m := 2; m <= 5; m++ {
					if n := len(u) / m; len(u)%m == 0 && slices.Equal(u[:len(u)-n], u[n:]) {
						laps = m
					}
				}
				real := float64(cal[0]*q) / float64(laps)
				if cal[0] == 1250 {
					real = real * float64(len(u)) / 10
				}
				if r := real / float64(turn); l.runs() != nil && (r < 0.69 || r > 1.45) {
					t.Fatal("темп далеко от игры", cal, turn, q, u, real)
				}
				for i, c := range u { // красный и синий рядом не стоят
					if l.runs() != nil && apart(c, u[(i+1)%len(u)]) > 300 {
						t.Fatal("цвета смешаются", u)
					}
				}
			}
		}
	}
	was := make([]byte, ledSize)
	for i := range was {
		was[i] = byte(i % 90)
	}
	copy(was, []byte{0, 2, 1, 0, 4, 50, 60, 4, 3})
	f, l := newFake(0)
	f.led[2] = append([]byte{}, was...)
	one := looped(was, blink(flash.runs(), 10), 70, 1, 0)
	if one[5] != 1 || !ours(one) || ours(was) {
		t.Fatal("заголовок или пометка")
	}
	if n := len(lightFrames(1, 2, one)); n != 15 {
		t.Fatal("кадров", n)
	}
	if two := looped(was, blink(flash.runs(), 10), 70, 1, 1); bytes.Equal(two[:10], one[:10]) {
		t.Fatal("заголовок не изменился")
	}
	apply := func(img []byte) []byte {
		if !l.put(lightFrames(1, 2, img), time.Second) {
			t.Fatal("не записалось")
		}
		for _, fr := range lightFrames(1, 2, img)[1:] {
			copy(f.led[2][int(fr[12])*piece:], fr[1:11])
		}
		return f.led[2]
	}
	got := apply(one)
	for g := range 4 {
		if want := append(append(bytes.Repeat([]byte{100, 0, 0}, 4), 0, 0, 0), append(bytes.Repeat([]byte{0, 0, 100}, 4), 0, 0, 0)...); !bytes.Equal(got[20+g*30:50+g*30], want) {
			t.Fatalf("%x", got[:140])
		}
	}
	if got[4] != 9 || got[8] != 3 || got[6] != 70 {
		t.Fatalf("%x", got[:10])
	}
	if !bytes.Equal(apply(was), was) {
		t.Fatal("профиль вернулся не целиком")
	}
}

// Погоня целиком: ровный цвет, мигалка, снова ровный. Записей мало, и между ними отдых.
func TestChase(t *testing.T) {
	p := painter{loops: true}
	type write struct {
		at   int
		loop bool
	}
	var got []write
	for ms := 0; ms < 120000; ms += 25 {
		now := time.Duration(ms+1000) * time.Millisecond
		c := [3]byte{0, 90, 200}
		if ms > 20000 && ms < 80000 {
			c = [3]byte{255, 0, 0}
			if ms/350%2 == 0 {
				c = [3]byte{0, 0, 255}
			}
		}
		p.ask(c, now)
		if _, ok := p.due(now, 50, true); ok {
			got = append(got, write{ms, p.loop != nil})
			p.done(true, now)
		}
	}
	t.Log(got)
	if len(got) != 3 || got[0].loop || !got[1].loop || got[2].loop || got[1].at > 24000 || got[2].at > 82000 {
		t.Fatal(got)
	}
}
