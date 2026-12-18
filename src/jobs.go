package main

import (
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"time"
)

// Slot — всё, что окно знает об одном профиле геймпада.
type Slot struct {
	Slot   int     `json:"slot"`
	Active int     `json:"active"` // −1, если геймпад не сказал
	Cfg    string  `json:"cfg"`
	Led    string  `json:"led"`
	Set    *padSet `json:"set,omitempty"`
	Warn   string  `json:"warn,omitempty"`
}

type want struct {
	Slot  int    `json:"slot"`
	Cfg   string `json:"cfg"`
	Led   string `json:"led"`
	Was   Slot   `json:"was"` // что окно прочитало перед правкой, уходит в копию
	Name  string `json:"name"`
	Sleep int    `json:"sleep"`
	Quick bool   `json:"quick"`
	On    bool   `json:"on"`
}

func readSlot(l *link, slot int) (s Slot, err error) {
	s.Active = -1
	if a, err := l.active(); err == nil && a >= 0 && a < slots {
		s.Active = a
	}
	if slot < 0 {
		slot = max(s.Active, 0)
	}
	if slot >= slots {
		return s, errors.New("Нет такого профиля")
	}
	s.Slot = slot
	c, err := l.readImage(kindCfg, slot)
	if err != nil {
		return s, err
	}
	d, err := l.readImage(kindLed, slot)
	if err != nil {
		return s, err
	}
	s.Cfg, s.Led = hex.EncodeToString(c), hex.EncodeToString(d)
	return s, nil
}

func snapshot(s Slot, name string, now time.Time) string {
	b, _ := json.Marshal(map[string]any{"type": typeBack, "v": 1, "time": now.Format(time.RFC3339), "slot": s.Slot, "name": name, "cfg": s.Cfg, "led": s.Led})
	return string(b)
}

// saveSlot: сначала копия старого, потом запись изменившихся образов с проверкой.
func saveSlot(l *link, f files, w want, now time.Time) (Slot, error) {
	cfg, e1 := hex.DecodeString(w.Cfg)
	led, e2 := hex.DecodeString(w.Led)
	was, e3 := hex.DecodeString(w.Was.Cfg)
	wasLed, e4 := hex.DecodeString(w.Was.Led)
	if errors.Join(e1, e2, e3, e4) != nil || w.Slot < 0 || w.Slot >= slots || w.Was.Slot != w.Slot || len(cfg) != len(was) || len(cfg)%piece != 0 || len(led) != ledSize || len(wasLed) != ledSize {
		return Slot{}, errors.New("Повреждённые данные, запись отменена")
	}
	if !version3(was) || !version3(cfg) || cfg[0] != was[0] || cfg[1] != was[1] || cfg[2] != was[2] {
		return Slot{}, errors.New("Этот формат профиля программа не знает, запись отменена")
	}
	if err := f.write("backups", fmt.Sprintf("%s профиль %d", now.Format("2006-01-02 15-04-05"), w.Slot+1), snapshot(w.Was, w.Name, now)); err != nil {
		return Slot{}, fmt.Errorf("Не удалось сохранить копию, запись отменена: %w", err)
	}
	if w.Cfg != w.Was.Cfg {
		if err := l.store(kindCfg, w.Slot, cfg); err != nil {
			return Slot{}, err
		}
	}
	if w.Led != w.Was.Led {
		if err := l.store(kindLed, w.Slot, led); err != nil {
			return Slot{}, err
		}
	}
	id := uint16(cfg[cfgID])<<8 | uint16(cfg[cfgID+1])
	if w.Cfg == w.Was.Cfg {
		id = (id + 1) & 0x7fff
	}
	// Запись уже проверена чтением, поэтому молчание на команду сохранения — предупреждение, а не отказ.
	warn := l.commit(id)
	s, err := readSlot(l, w.Slot)
	for k := 0; k < 3 && err == errSilent; k++ { // пока сохраняет, геймпад может молчать
		s, err = readSlot(l, w.Slot)
	}
	if err == nil && warn != nil {
		s.Warn = warn.Error()
	}
	return s, err
}

const cfgID = 225 // номер версии профиля

// job выполняет просьбу окна к геймпаду.
func job(l *link, f files, op string, w want) (any, error) {
	switch op {
	case "read":
		s, err := readSlot(l, w.Slot)
		if err == nil {
			if set, e := l.settings(); e == nil {
				s.Set = &set
			}
		}
		return s, err
	case "write":
		return saveSlot(l, f, w, time.Now())
	case "activate":
		return nil, l.activate(w.Slot)
	case "active":
		return l.active()
	case "set":
		return l.setSettings(padSet{w.Sleep, w.Quick})
	case "calibrate":
		return nil, l.calibrate(w.On)
	}
	return nil, errors.New("Неизвестная команда")
}
