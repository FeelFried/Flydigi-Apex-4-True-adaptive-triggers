package main

import (
	"encoding/binary"
	"io"
	"math"
	"net"
	"sync/atomic"
	"testing"
	"time"
)

type usbHost struct {
	t   *testing.T
	c   net.Conn
	seq uint32
}

func (h *usbHost) read(n int) []byte {
	b := make([]byte, n)
	h.c.SetReadDeadline(time.Now().Add(2 * time.Second))
	if _, err := io.ReadFull(h.c, b); err != nil {
		h.t.Fatal(err)
	}
	return b
}

func (h *usbHost) send(in bool, ep, n int, setup, data []byte, packets int) {
	h.seq++
	be := binary.BigEndian
	b := make([]byte, 48)
	be.PutUint32(b, 1)
	be.PutUint32(b[4:], h.seq)
	if in {
		be.PutUint32(b[12:], 1)
	}
	be.PutUint32(b[16:], uint32(ep))
	be.PutUint32(b[24:], uint32(n))
	be.PutUint32(b[32:], uint32(packets))
	copy(b[40:], setup)
	b = append(b, data...)
	for i := range packets {
		for _, v := range []int{i * n / packets, n / packets, 0, 0} {
			b = be.AppendUint32(b, uint32(v))
		}
	}
	h.c.Write(b)
}

func (h *usbHost) ctl(setup ...byte) (int32, []byte) {
	n := int(setup[6]) | int(setup[7])<<8
	h.send(true, 0, n, setup, nil, 0)
	r := h.read(48)
	return int32(binary.BigEndian.Uint32(r[20:])), h.read(int(binary.BigEndian.Uint32(r[24:])))
}

func TestUSB(t *testing.T) {
	outs, pcm := make(chan []byte, 9), atomic.Int64{}
	d, err := newUSB(func(b []byte) { outs <- b }, func(b []byte) { pcm.Add(int64(len(b))) }, func(bool) {})
	if err != nil {
		t.Fatal(err)
	}
	defer d.stop()
	c, err := net.Dial("tcp4", d.ln.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	h := &usbHost{t: t, c: c}
	id := make([]byte, 40)
	copy(id, []byte{1, 0x11, 0x80, 3})
	copy(id[8:], "1-1")
	c.Write(id)
	if r := h.read(320); r[7] != 0 || string(r[8+256:8+259]) != "1-1" || r[8+302] != 0x0c || r[8+303] != 0xe6 {
		t.Fatal("подключение", r)
	}
	for _, x := range []struct {
		s []byte
		n int
	}{{[]byte{0x80, 6, 0, 1, 0, 0, 18, 0}, 18}, {[]byte{0x80, 6, 0, 2, 0, 0, 9, 0}, 9}, {[]byte{0x80, 6, 0, 2, 0, 0, 255, 0}, 227}, {[]byte{0x81, 6, 0, 0x22, 3, 0, 0x51, 1}, 337},
		{[]byte{0x80, 6, 2, 3, 9, 4, 255, 0}, 60}, {[]byte{0xa1, 1, 5, 3, 3, 0, 41, 0}, 41}, {[]byte{0xa1, 1, 9, 3, 3, 0, 64, 0}, 20}, {[]byte{0xa1, 1, 0x20, 3, 3, 0, 64, 0}, 64}, {[]byte{0xa1, 0x82, 0, 2, 0, 2, 2, 0}, 2}} {
		if st, r := h.ctl(x.s...); st != 0 || len(r) != x.n {
			t.Fatalf("% x: %d, %d байт", x.s, st, len(r))
		}
	}
	if _, r := h.ctl(0xa1, 1, 0x20, 3, 3, 0, 64, 0); r[22] != 4 || r[44] != 0x30 || r[45] != 6 {
		t.Fatal("прошивка", r)
	}
	if _, r := h.ctl(0x80, 6, 0, 2, 0, 0, 255, 0); int(r[2]) != len(r) {
		t.Fatal("длина конфигурации")
	}
	if st, _ := h.ctl(0x80, 6, 0, 6, 0, 0, 10, 0); st != -32 {
		t.Fatal("чужой дескриптор", st)
	}
	// Отчёт геймпада: запрос ждёт, пока что-нибудь не придёт.
	h.send(true, 4, 64, nil, nil, 0)
	time.Sleep(20 * time.Millisecond)
	b := rest()
	b[9], b[23] = 0x10, 77
	d.push(dsFrame(0, b, [4]uint16{}, 0)[8:])
	if r := h.read(48 + 64); r[48] != 1 || r[48+5] != 77 || r[48+8] != 0x28 || r[48+33] != 0x80 {
		t.Fatal(r[48:])
	}
	// Время в отчётах растёт, даже если они идут подряд: иначе гироскоп в играх стоит.
	var was uint32
	for k := range 20 {
		d.push(dsFrame(0, b, [4]uint16{}, 0)[8:])
		if v := binary.LittleEndian.Uint32(d.last[28:]); k > 0 && int32(v-was) <= 0 {
			t.Fatal("время стоит")
		} else {
			was = v
		}
	}
	h.send(true, 4, 64, nil, nil, 0)
	h.read(48 + 64)
	// Отчёт игры.
	o := make([]byte, 48)
	o[0] = 2
	h.send(false, 3, 48, nil, o, 0)
	if r := h.read(48); binary.BigEndian.Uint32(r[24:]) != 48 || len(<-outs) != 48 {
		t.Fatal("отчёт игры")
	}
	// Звук: 30 запросов по 10 мс должны занять около 300 мс.
	t0 := time.Now()
	for range 30 {
		h.send(false, 1, 3840, nil, make([]byte, 3840), 10)
	}
	for range 30 {
		if r := h.read(48 + 160); r[35] != 10 || binary.BigEndian.Uint32(r[48+8:]) != 384 {
			t.Fatal(r)
		}
	}
	if g := time.Since(t0); g < 280*time.Millisecond || g > 400*time.Millisecond || pcm.Load() != 30*3840 {
		t.Fatal("темп звука", g, pcm.Load())
	}
	// Микрофон и отмена.
	h.send(true, 2, 1960, nil, nil, 10)
	if r := h.read(48 + 1920 + 160); r[35] != 10 {
		t.Fatal("микрофон")
	}
	h.send(true, 4, 64, nil, nil, 0)
	u := make([]byte, 48)
	binary.BigEndian.PutUint32(u, 2)
	binary.BigEndian.PutUint32(u[4:], 900)
	binary.BigEndian.PutUint32(u[20:], h.seq)
	c.Write(u)
	if r := h.read(48); r[3] != 4 || int32(binary.BigEndian.Uint32(r[20:])) != -104 {
		t.Fatal("отмена", r)
	}
	// После обрыва можно подключиться снова.
	c.Close()
	time.Sleep(50 * time.Millisecond)
	d.mu.Lock()
	free := d.conn == nil
	d.mu.Unlock()
	if !free {
		t.Fatal("не освободился")
	}
}

func tone(hz, l, r float64, ms int) (out []byte) {
	for i := range ms * 48 {
		s := math.Sin(2 * math.Pi * hz * float64(i) / hapRate)
		out = append(out, 0xff, 0x7f, 0xff, 0x7f) // динамик гремит, на моторы это не влияет
		for _, a := range []float64{l, r} {
			v := uint16(int16(a * s * 32767))
			out = append(out, byte(v), byte(v>>8))
		}
	}
	return
}

func TestHaptic(t *testing.T) {
	c := defaults
	run := func(h *Haptic, p []byte) (l, r []byte) {
		for ; len(p) > 0; p = p[min(len(p), 3840):] {
			h.feed(p[:min(len(p), 3840)])
			l, r = append(l, h.L), append(r, h.R)
		}
		return
	}
	last := func(b []byte) int { return int(b[len(b)-1]) }
	// Слабая вибрация даёт примерно нижнюю границу, полная — верхнюю, тишина — ноль.
	for _, x := range []struct {
		amp    float64
		lo, hi int
	}{{0, 0, 0}, {0.01, 0, 0}, {0.05, 26, 34}, {0.5, 70, 84}, {1, 120, 130}} {
		l, r := run(&Haptic{cfg: &c}, tone(150, x.amp, 0, 600))
		if v := last(l); v < x.lo || v > x.hi || last(r) != 0 {
			t.Errorf("громкость %v: %d %d", x.amp, v, last(r))
		}
	}
	// Ровный низкий гул не должен дробиться.
	l, _ := run(&Haptic{cfg: &c}, tone(40, 0.6, 0, 800))
	for _, v := range l[40:] {
		if int(v)-last(l) > 8 || last(l)-int(v) > 8 {
			t.Fatal("гул дрожит", l)
		}
	}
	// Щелчок подчёркнут в начале, а после него моторы замолкают.
	h := &Haptic{cfg: &c}
	run(h, tone(150, 0, 0, 100))
	l, _ = run(h, append(tone(170, 0.5, 0, 20), tone(1, 0, 0, 400)...))
	if l[1] < 100 || l[10] > 0 || last(l) != 0 {
		t.Fatal("щелчок", l)
	}
	// Деление по высоте.
	c.HapSplit = true
	l, r := run(&Haptic{cfg: &c}, tone(35, 0.5, 0.5, 500))
	if last(l) < last(r)+15 {
		t.Fatal("низкий", last(l), last(r))
	}
	l, r = run(&Haptic{cfg: &c}, tone(300, 0.5, 0.5, 500))
	if last(r) < last(l)+25 {
		t.Fatal("высокий", last(l), last(r))
	}
	for k := range 4 {
		if p, end := probe(k, 0); len(p) != 3840 || end {
			t.Fatal("проба")
		}
	}
}

func TestTouchEngine(t *testing.T) {
	e := engine()
	e.vibe(0, 0)
	e.touch(30, 0)
	now := time.Now()
	got := false
	for range 20 {
		now = now.Add(5 * time.Millisecond)
		for _, f := range e.tick(now) {
			if f[0] == 15 && f[1] == 30 && f[2] == 0 {
				got = true
			}
			if f[0] == 160 && f[4] != 0 {
				t.Fatal("курок не должен отвечать", f)
			}
		}
	}
	if !got {
		t.Fatal("моторы молчат")
	}
}
