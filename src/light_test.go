package main

import (
	"bytes"
	"testing"
	"time"
)

func TestLight(t *testing.T) {
	b := dsReport(0, 0)
	b[2], b[45], b[46], b[47] = 4, 1, 2, 3
	if o, _ := parseDS(b); o.Light == nil || *o.Light != [3]byte{1, 2, 3} || o.Motors {
		t.Fatal(o)
	}
	b[2] = 0
	if o, _ := parseDS(b); o.Light != nil {
		t.Fatal("чужой цвет")
	}
	f, l := newFake(0)
	was := append([]byte{}, f.led[2]...)
	one := steady(was, [3]byte{255, 0, 51}, 40, 1)
	for _, way := range []int{1, 3} {
		f.led[2] = append([]byte{}, was...)
		if !l.put(lightFrames(way, 2, one), time.Second) {
			t.Fatal("не записалось", way)
		}
		if way == 1 {
			f.led[2] = f.buf // геймпад ждёт остальные куски; смотрим, что дошли нужные
		}
		got := f.led[2]
		if got[8] != 5 || got[6] != 40 || !bytes.Equal(got[20:23], []byte{100, 0, 20}) || !bytes.Equal(got[110:113], []byte{100, 0, 20}) || !bytes.Equal(got[490:497], was[490:497]) {
			t.Fatalf("%d %x", way, got[:130])
		}
		if f.saved != 0 {
			t.Fatal("цвет игры сохранён в постоянную память")
		}
	}
	if !ours(one) || ours(was) || len(lightFrames(1, 2, one)) != 7 {
		t.Fatal("пометка")
	}
	two := steady(was, [3]byte{255, 0, 51}, 40, 2)
	if two[5] == one[5] || two[5] == was[5] || one[5] == was[5] {
		t.Fatal("заголовок не изменился, цвет не загорится")
	}
	// Глухой геймпад: начало записи уходит один раз, без повторов.
	sent := 0
	mute := &link{send: func([]byte) error { sent++; return nil }, in: make(chan []byte)}
	if mute.put(lightFrames(3, 0, one), 50*time.Millisecond) || sent != 1 {
		t.Fatal("повторяет начало", sent)
	}
	if x := steady(was, [3]byte{}, 40, 1); x[8] != 6 {
		t.Fatal("чёрный должен гасить")
	}
}

func TestPainter(t *testing.T) {
	var p painter
	var at []int
	play := func(from, to int, ok bool, c func(ms int) [3]byte) int {
		at = nil
		for ms := from; ms < to; ms += 50 {
			now := time.Duration(ms+1000) * time.Millisecond
			p.ask(c(ms), now)
			if _, due := p.due(now, 50, true); due {
				at = append(at, ms)
				p.done(ok, now)
			}
		}
		return len(at)
	}
	rainbow := func(ms int) [3]byte { return [3]byte{byte(ms / 10), 200, 0} }
	police := func(ms int) [3]byte { // по 700 мс, как мигалка в погоне
		if ms/700%2 == 0 {
			return [3]byte{255, 0, 0}
		}
		return [3]byte{0, 0, 255}
	}
	if n := play(0, 60000, true, rainbow) + play(60000, 180000, true, police); n != 0 {
		t.Fatal("гонится за миганием", n)
	}
	if n := play(180000, 200000, true, func(ms int) [3]byte { return [3]byte{200, byte(ms / 50 % 5), 0} }); n != 1 || at[0] > 182000 {
		t.Fatal("ровный цвет", at)
	}
	slow := func(ms int) [3]byte { return police(ms * 7 / 20) }       // по две секунды на цвет: каждый успевает установиться
	if play(200000, 260000, true, slow); len(at) < 4 || len(at) > 5 { // красим, но с отдыхом
		t.Fatal(at)
	}
	for i := 1; i < len(at); i++ {
		if at[i]-at[i-1] < 15000 {
			t.Fatal("слишком часто", at)
		}
	}
	if play(300000, 600000, false, slow); len(at) != 4 { // примерно 0, 30, 90, 210 секунд
		t.Fatal("после неудач не отдыхает", at)
	}
}

// Паузу между сменами задаёт человек, и новая действует сразу.
func TestLightGap(t *testing.T) {
	for _, gap := range []int{3, 40} {
		p, at := painter{every: 100 * time.Second}, []int{}
		for ms := 0; ms < 200000; ms += 50 {
			if ms == 5000 {
				p.every = time.Duration(gap) * time.Second
			}
			now := time.Duration(ms+1000) * time.Millisecond
			p.ask([3]byte{255 * byte(ms/2000%2), 0, 200}, now)
			if _, ok := p.due(now, 50, true); ok {
				at = append(at, ms)
				p.done(true, now)
			}
		}
		for i := 1; i < len(at); i++ {
			if d := at[i] - at[i-1]; d < gap*1000 || d > gap*1000+4100 {
				t.Fatal(gap, at)
			}
		}
		if len(at) < 4 {
			t.Fatal(gap, at)
		}
	}
	// Без паузы: каждый ровный цвет загорается через полторы секунды.
	p, n := painter{every: 1}, 0
	for ms := 0; ms < 40000; ms += 50 {
		now := time.Duration(ms+1000) * time.Millisecond
		p.ask([3]byte{255 * byte(ms/2000%2), 0, 200}, now)
		if _, ok := p.due(now, 50, true); ok {
			n++
			p.done(true, now)
		}
	}
	if n != 20 {
		t.Fatal(n)
	}
	c := defaults
	if c.LightGap = -4; c.LightGap < 0 {
		c.fix()
	}
	if c.LightGap != 0 || defaults.LightGap != 15 {
		t.Fatal(c.LightGap)
	}
}

// В покое команды не идут вовсе: раньше курок щёлкал каждые три секунды.
func TestQuiet(t *testing.T) {
	for kind := range 2 {
		for _, q := range []Effect{{}, {1, [5]int{40, 100}}} {
			e := engine()
			e.cfg.Kind, e.cfg.Mix[0].Quiet = kind, q
			e.refresh()
			now, late := time.Now(), 0
			for k := 0; k < 20000; k += 5 {
				now = now.Add(5 * time.Millisecond)
				if n := len(e.tick(now)); k > 2000 {
					late += n
				}
			}
			if late != 0 {
				t.Fatal(kind, q, late)
			}
		}
	}
}

func TestDirect(t *testing.T) {
	if f := directFrame(4, [3]byte{255, 128, 0}, 50); string(f) != string([]byte{0xe0, 127, 64, 0}) {
		t.Fatalf("%x", f)
	}
	if f := directFrame(5, [3]byte{255, 0, 255}, 100); string(f) != string([]byte{0xe0, 100, 0, 100}) {
		t.Fatalf("%x", f)
	}
	for v, want := range map[int]int{1: 1, 2: 0, 3: 3, 4: 0, 5: 0, 6: 0} {
		c := defaults
		c.Light = v
		if c.fix(); c.Light != want {
			t.Fatal(v, c.Light)
		}
	}
}

// По кабелю каждый новый цвет игры уходит в геймпад вскоре после смены, без долгих пауз.
func TestWired(t *testing.T) {
	p, at := painter{wired: true, every: wiredEvery}, []int{}
	for ms := 0; ms < 20000; ms += 50 {
		now := time.Duration(ms+1000) * time.Millisecond
		p.ask([3]byte{255 * byte(ms/1000%2), 0, 200}, now)
		if _, ok := p.due(now, 50, true); ok {
			at = append(at, ms)
			p.done(true, now)
		}
	}
	if len(at) != 20 {
		t.Fatal(at)
	}
	for _, ms := range at {
		if d := ms % 1000; d < 150 || d > 400 {
			t.Fatal(at)
		}
	}
}

func TestRAM(t *testing.T) {
	f, l := newFake(0)
	was, flash := append([]byte{}, f.led[2]...), append([]byte{}, f.flash[2]...)
	one := steady(was, [3]byte{255, 0, 51}, 40, 1)
	if !l.put(ramFrames(2, one), time.Second) || !bytes.Equal(f.led[2][:23], one[:23]) || !bytes.Equal(f.led[2][110:113], one[110:113]) || !ours(f.led[2]) {
		t.Fatal("цвет не дошёл")
	}
	if !l.put(ramFrames(2, was), time.Second) || !bytes.Equal(f.led[2][:141], was[:141]) {
		t.Fatal("подсветка профиля не вернулась")
	}
	if !bytes.Equal(f.flash[2], flash) || f.saved != 0 {
		t.Fatal("запись во флеш")
	}
	for s, want := range map[string]bool{"04fff05403fc639154376804020002ec": true, "04fff05403fc639154356804020002ec": false} {
		if p, ok := parseInfo(unhex(s)); !ok || p.RAM != want || p.Wired {
			t.Fatal(p, ok)
		}
	}
}

// После мигалки игра один раз просит ровный цвет: он должен уйти быстро и повториться дважды.
func TestStillAfterFlash(t *testing.T) {
	blue := [3]byte{0, 0, 220}
	for _, period := range []int{400, 740, 2000, 2920} {
		for _, stop := range []int{12000, 12130, 12777} {
			p := &painter{loops: true, wired: true, every: radioEvery, ram: true}
			looped, at := false, []int{}
			for ms := 0; ms < 40000; ms += 10 {
				now := time.Duration(ms+5000) * time.Millisecond
				c := blue
				if ms < stop && ms%period < period/2 {
					c = [3]byte{220, 0, 0}
				}
				if ms == 0 || c != p.want {
					p.ask(c, now)
				}
				if ms%50 == 0 {
					if col, due := p.due(now, 80, true); due {
						p.done(true, now)
						if ms < stop {
							looped = p.loop != nil
						} else if col == blue && p.loop == nil {
							at = append(at, ms-stop)
						}
					}
				}
			}
			if !looped || len(at) != 1+echoes || at[0] > 2700 || at[1]-at[0] < 2500 {
				t.Error(period, stop, looped, at)
			}
		}
	}
}
