package main

import (
	"bytes"
	"math/rand"
	"testing"
	"time"
)

// fakePad — геймпад в памяти: теряет часть пакетов и отвечает в формате Apex 4.
type fakePad struct {
	cfg, led [4][]byte
	cur      int
	lose     float64
	set      padSet
	r        *rand.Rand
	out      chan []byte
	kind     byte
	slot, n  int
	buf      []byte
	got      []bool
	mute     bool // не отвечает на команду сохранения
	stuck    bool // не принимает данные
	spoil    bool
	writes   int
	saved    int
	flash    [4][]byte // подсветка во флеше: пишется поверх без стирания, стирает её только запись настроек
}

func reply(idx, code byte, data []byte) []byte {
	b := make([]byte, 32)
	b[0], b[1], b[2], b[3], b[15] = 4, 0xff, 0xf0, idx, code
	copy(b[5:15], data)
	return b
}

func (f *fakePad) say(b []byte) {
	if f.r.Float64() >= f.lose {
		select {
		case f.out <- b:
		default:
		}
	}
}

func (f *fakePad) send(x []byte) error {
	if f.r.Float64() < f.lose {
		return nil
	}
	x = append(append([]byte{}, x...), make([]byte, 16)...)
	switch {
	case x[0] == 0xeb && x[1] == 0xa0:
		b := reply(0xaa, 0, nil)
		b[4], b[5] = 0xac, byte(f.cur)
		f.say(b)
	case x[0] == 0xeb || x[0] == 0xe5:
		img := f.cfg[x[1]]
		if x[0] == 0xe5 {
			img = f.led[x[1]]
		}
		for i := 0; i*10 < len(img); i++ {
			f.say(reply(byte(i), x[0], img[i*10:i*10+10]))
			f.say(append([]byte{4, 0xfe}, make([]byte, 30)...))
		}
	case x[0] == 0xea || x[0] == 0xe7:
		if f.stuck {
			return nil
		}
		f.writes++
		f.kind, f.n, f.slot = x[0], int(x[1]), int(x[3])
		if x[0] == 0xe7 {
			f.n, f.slot = int(x[2]), int(x[1])
		}
		f.buf, f.got = make([]byte, f.n*10), make([]bool, f.n)
		f.say(reply(0, x[0], nil))
	case x[0] == 0xe6: // начало, число кусков, пустой, слот
		f.kind, f.n, f.slot = x[0], int(x[2]), int(x[4])
		f.buf, f.got = append([]byte{}, f.led[f.slot]...), make([]bool, f.n)
		f.say(reply(0xff, ackRAM, nil))
	case x[0] == 0x22 || x[0] == 0x33:
		i := int(x[12])
		if i >= f.n || x[11] != 0xa0 {
			return nil
		}
		copy(f.buf[i*10:], x[1:11])
		f.got[i] = true
		code := byte(0xea)
		if x[0] == 0x33 {
			code = 0x33
		}
		f.say(reply(byte(i+1), code, nil))
		if f.kind == 0xe6 { // применяет по последнему номеру, что бы ни пропустили; во флеш не пишет
			if i == f.n-1 {
				f.led[f.slot] = append([]byte{}, f.buf...)
			}
			return nil
		}
		for _, g := range f.got {
			if !g {
				return nil
			}
		}
		img := append([]byte{}, f.buf...)
		if f.spoil {
			img[300] ^= 1
		}
		if f.kind == 0xea {
			f.cfg[f.slot] = img
			f.flash[f.slot] = bytes.Repeat([]byte{0xff}, 500)
		} else {
			f.led[f.slot] = img
			for i := range img {
				f.flash[f.slot][i] &= img[i]
			}
		}
	case x[0] == 0x50 && x[1] == 3:
		f.saved++
		if f.mute {
			return nil
		}
		b := reply(0x50, 0, nil)
		b[4], b[5] = 3, 1
		f.say(b)
	case x[0] == 0x50 && x[1] == 5:
		if s := signed(x[0], x[1], x[2]); s[3] == x[3] {
			f.cur = int(x[2])
		}
	case x[0] == 0xf2 && x[1] == 2:
		f.set.Sleep = int(x[2])
	case x[0] == 0xfa && x[1] == 0xa2:
		f.set.Quick = x[2] == 1
	case x[0] == 0xf2 && x[1] == 3:
		b := reply(0xf2, 0, nil)
		b[4], b[5] = 3, byte(f.set.Sleep)
		if f.set.Quick {
			b[6] = 1
		}
		f.say(b)
	}
	return nil
}

func newFake(lose float64) (*fakePad, *link) {
	f := &fakePad{lose: lose, r: rand.New(rand.NewSource(1)), out: make(chan []byte, 512), set: padSet{Sleep: 15}}
	for i := range f.cfg {
		f.cfg[i], f.led[i] = make([]byte, 790), make([]byte, 500)
		f.r.Read(f.cfg[i])
		f.r.Read(f.led[i])
		f.flash[i] = append([]byte{}, f.led[i]...)
		f.cfg[i][0], f.cfg[i][1] = 0, 3
	}
	return f, &link{send: f.send, in: f.out}
}

func TestReadWrite(t *testing.T) {
	for _, lose := range []float64{0, 0.02} {
		f, l := newFake(lose)
		c, err := l.readImage(kindCfg, 2)
		if err != nil || !bytes.Equal(c, f.cfg[2]) || !version3(c) {
			t.Fatal(lose, err, len(c))
		}
		c[145] = 7
		if err := l.store(kindCfg, 2, c); err != nil {
			t.Fatal(err)
		}
		if f.cfg[2][145] != 7 || !bytes.Equal(f.cfg[2], c) {
			t.Fatal("не записалось")
		}
		d, err := l.readImage(kindLed, 1)
		if err != nil || !bytes.Equal(d, f.led[1]) {
			t.Fatal(err)
		}
		d[20] = 99
		if err := l.store(kindLed, 1, d); err != nil || f.led[1][20] != 99 {
			t.Fatal(err)
		}
	}
}

func TestPadFailures(t *testing.T) {
	defer func(a, b time.Duration) { startWait, saveWait = a, b }(startWait, saveWait)
	startWait, saveWait = 100*time.Millisecond, 100*time.Millisecond
	f, l := newFake(0)
	c, _ := l.readImage(kindCfg, 0)
	was := append([]byte{}, f.cfg[0]...)
	f.stuck = true
	c[200]++
	if err := l.store(kindCfg, 0, c); err == nil || !bytes.Equal(was, f.cfg[0]) {
		t.Fatal("отказ не замечен", err)
	}
	f.stuck, f.spoil = false, true
	if err := l.store(kindCfg, 0, c); err == nil || f.writes != 3 {
		t.Fatal("порча не замечена", err, f.writes)
	}
	f.lose = 1
	if _, err := l.readImage(kindCfg, 0); err != errSilent {
		t.Fatal(err)
	}
}

func TestPadSettings(t *testing.T) {
	f, l := newFake(0)
	if err := l.activate(3); err != nil || f.cur != 3 {
		t.Fatal(err)
	}
	s, err := l.setSettings(padSet{60, true})
	if err != nil || s != (padSet{60, true}) || f.set != s {
		t.Fatal(s, err)
	}
	// Байты, снятые с исходной программы: 05 50 05 01 и сумма.
	if b := signed(0x50, 5, 1); b[3] != 0x5b {
		t.Fatal(b)
	}
}
