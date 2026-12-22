package main

import (
	"bytes"
	"encoding/hex"
	"strings"
	"testing"
	"time"
)

func TestSaveSlot(t *testing.T) {
	pad, l := newFake(0.01)
	f := files{t.TempDir()}
	pad.cur = 2
	x, err := job(l, f, "read", want{Slot: -1})
	s := x.(Slot)
	if err != nil || s.Slot != 2 || s.Active != 2 || s.Set == nil {
		t.Fatal(s, err)
	}
	c, _ := hex.DecodeString(s.Cfg)
	c[150]++
	r, err := job(l, f, "write", want{Slot: 2, Cfg: hex.EncodeToString(c), Led: s.Led, Was: s, Name: "Гонка"})
	if err != nil || r.(Slot).Cfg != hex.EncodeToString(pad.cfg[2]) || pad.cfg[2][150] != c[150] {
		t.Fatal(err)
	}
	b, _ := f.list("backups")
	if len(b) != 1 {
		t.Fatal(b)
	}
	if d, _ := f.read("backups", b[0]); !strings.Contains(d, s.Cfg) || !strings.Contains(d, "Гонка") {
		t.Fatal("копия не та")
	}
	if pad.saved != 1 || r.(Slot).Warn != "" {
		t.Fatal("сохранение", pad.saved, r.(Slot).Warn)
	}
	// Геймпад промолчал на команду сохранения: запись всё равно удалась, команда ушла один раз.
	defer func(d time.Duration) { saveWait = d }(saveWait)
	saveWait, pad.mute, pad.lose = 50*time.Millisecond, true, 0
	c[151]++
	r, err = job(l, f, "write", want{Slot: 2, Cfg: hex.EncodeToString(c), Led: s.Led, Was: r.(Slot)})
	if err != nil || r.(Slot).Warn == "" || pad.cfg[2][151] != c[151] || pad.saved != 2 {
		t.Fatal("молчание принято за отказ", err, pad.saved)
	}
	n := pad.writes
	bad := append([]byte{}, c...)
	bad[1] = 9
	if _, err := job(l, f, "write", want{Slot: 2, Cfg: hex.EncodeToString(bad), Led: s.Led, Was: s}); err == nil || pad.writes != n {
		t.Fatal("чужая версия записана")
	}
	if _, err := job(l, f, "write", want{Slot: 1, Cfg: s.Cfg, Led: s.Led, Was: s}); err == nil || pad.writes != n {
		t.Fatal("не тот профиль")
	}
	for i := range 130 {
		f.write("backups", time.Unix(int64(i)*60, 0).UTC().Format("2006-01-02 15-04-05"), "{}")
	}
	if b, _ := f.list("backups"); len(b) != keepBackups {
		t.Fatal(len(b))
	}
	if err := f.write("profiles", `../a:b`, "x"); err != nil {
		t.Fatal(err)
	}
	if p, _ := f.list("profiles"); len(p) != 1 || strings.ContainsAny(p[0], `/:`) {
		t.Fatal(p)
	}
}

// Подсветка и настройки лежат в одном секторе: любая запись должна оставить во флеше обе половины целыми.
func TestFlashKeeps(t *testing.T) {
	keepWait = 0
	pad, l := newFake(0)
	led := append([]byte{}, pad.led[2]...)
	if err := l.writeImage(kindLed, 2, steady(led, [3]byte{255, 0, 0}, 80, 1)); err != nil || bytes.Equal(pad.flash[2], led) || !worn(pad.flash[2], led) {
		t.Fatal("имитатор не портит флеш", err)
	}
	cfg, err := l.readImage(kindCfg, 2)
	if err != nil {
		t.Fatal(err)
	}
	if err := l.keep(2, cfg, led); err != nil || !bytes.Equal(pad.flash[2], led) || !bytes.Equal(pad.cfg[2], cfg) {
		t.Fatal("подсветка во флеше не восстановлена", err)
	}
	if worn(led, led) || worn([]byte{2}, []byte{1}) || !worn([]byte{0x10}, []byte{0x32}) {
		t.Fatal("worn")
	}
}
