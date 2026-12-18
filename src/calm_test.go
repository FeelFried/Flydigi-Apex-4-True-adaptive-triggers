package main

import (
	"testing"
	"time"
)

func TestHands(t *testing.T) {
	b := rest()
	b[8] = 0x10 // неизвестный бит — не нажатие
	if busyHands(b) {
		t.Fatal("покой")
	}
	for i, v := range map[int]byte{7: 4, 8: 8, 9: 1, 10: 1, 17: 160, 22: 90, 23: 200} {
		b = rest()
		if b[i] = v; !busyHands(b) {
			t.Fatal(i)
		}
	}
	// Пока нельзя, ждём сколько понадобится.
	run := func(quiet func(ms int) bool) int {
		var p painter
		for ms := 0; ms < 60000; ms += 50 {
			now := time.Duration(ms+1000) * time.Millisecond
			p.ask([3]byte{255, 0, 0}, now)
			if _, ok := p.due(now, 50, quiet(ms)); ok {
				return ms
			}
		}
		return -1
	}
	if at := run(func(int) bool { return true }); at > 1600 {
		t.Fatal(at)
	}
	if at := run(func(ms int) bool { return ms > 5000 }); at < 5000 || at > 5100 {
		t.Fatal(at)
	}
	if at := run(func(int) bool { return false }); at != -1 {
		t.Fatal(at)
	}
}

// После команды геймпад молчит пять секунд, а профиль всё-таки меняет.
func TestActivateSlow(t *testing.T) {
	f, l := newFake(0)
	sent, real := 0, l.send
	var deaf time.Time
	l.send = func(b []byte) error {
		if b[0] == 0x50 && b[1] == 5 {
			sent++
			f.cur = 2
			deaf = time.Now().Add(3 * time.Second)
			return nil
		}
		if time.Now().Before(deaf) {
			return nil
		}
		return real(b)
	}
	if err := l.activate(2); err != nil || sent != 1 {
		t.Fatal(err, sent)
	}
}
