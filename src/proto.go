package main

// Чтение и запись настроек Apex 4 по HID (режим DInput).
// Кадры здесь без номера отчёта, ответы — с ним (первый байт 4).

import (
	"bytes"
	"errors"
	"fmt"
	"time"
)

const (
	piece    = 10
	cfgMin   = 79 * piece // меньше профиль третьей версии не бывает: имя лежит в байтах 770–785
	cfgMax   = 84 * piece
	ledSize  = 50 * piece
	slots    = 4
	kindCfg  = 0xeb
	kindLed  = 0xe5
	ackCfg   = 0xea
	ackLed   = 0xe7
	ackLed2  = 0x33
	typeBack = "apex4-profile"
)

var startWait, saveWait, keepWait = 5 * time.Second, 4 * time.Second, 500 * time.Millisecond

var errSilent = errors.New("Геймпад не отвечает. Проверьте, что он включён, и закройте Space Station.")

// link — открытый служебный канал: send отправляет кадр, in приносит ответы.
type link struct {
	send func([]byte) error
	in   chan []byte
}

func (l *link) drain() {
	for {
		select {
		case <-l.in:
		default:
			return
		}
	}
}

// wait ждёт ответ, который подходит под условие.
func (l *link) wait(d time.Duration, ok func([]byte) bool) []byte {
	t := time.NewTimer(d)
	defer t.Stop()
	for {
		select {
		case b, open := <-l.in:
			if !open {
				return nil
			}
			if len(b) >= 16 && b[0] == 4 && ok(b) {
				return b
			}
		case <-t.C:
			return nil
		}
	}
}

// signed дописывает контрольную сумму: номер отчёта 5 плюс все байты.
func signed(b ...byte) []byte {
	s := byte(5)
	for _, v := range b {
		s += v
	}
	return append(b, s)
}

func (l *link) ask(d time.Duration, frame []byte, ok func([]byte) bool) ([]byte, error) {
	for range 4 {
		l.drain()
		if err := l.send(frame); err != nil {
			return nil, err
		}
		if b := l.wait(d, ok); b != nil {
			return b, nil
		}
	}
	return nil, errSilent
}

type padInfo struct {
	ID      int    `json:"id"`
	Fw      string `json:"fw"`
	Battery int    `json:"battery"`
	Wired   bool   `json:"wired"`
	RAM     bool   `json:"ram"` // прошивка меняет цвет ламп без записи во флеш
}

func parseInfo(b []byte) (p padInfo, ok bool) {
	id, fw, ok := info(b)
	if !ok {
		return p, false
	}
	return padInfo{int(id), fmt.Sprintf("%d.%d.%d.%d", fw[0], fw[1], fw[2], fw[3]), min(max((int(b[11])-98)*100/16, 0), 100), b[13] == 1, int(b[10])<<8|int(b[9]) >= ramFw}, true
}

func isApex4(id int) bool {
	switch id {
	case 84, 86, 87, 92, 93, 102, 103, 104:
		return true
	}
	return false
}

// active — номер профиля, с которым геймпад сейчас работает.
func (l *link) active() (int, error) {
	b, err := l.ask(250*time.Millisecond, []byte{0xeb, 0xa0}, func(b []byte) bool { return b[3] == 0xaa && b[4] == 0xac })
	if err != nil {
		return 0, err
	}
	return int(b[5]), nil
}

// activate просит геймпад перейти на профиль и проверяет, что он послушался.
func (l *link) activate(n int) error {
	if n < 0 || n >= slots {
		return errors.New("Нет такого профиля")
	}
	// Меняя профиль, геймпад может молчать секунд десять и больше. Молчание — не отказ, и команду поверх него не повторяем.
	end := time.Now().Add(25 * time.Second)
	for range 4 {
		if err := l.send(signed(0x50, 5, byte(n))); err != nil {
			return err
		}
		for said := 0; said < 3 && time.Now().Before(end); {
			time.Sleep(150 * time.Millisecond)
			a, err := l.active()
			if err != nil {
				continue
			}
			if a == n {
				return nil
			}
			said++ // ответил, но профиль прежний
		}
	}
	return errors.New("Геймпад не переключил профиль. Включите быстрое переключение на странице «Геймпад» и нажмите Select и " + string("ABXY"[n]) + ".")
}

// readImage собирает профиль или подсветку из пакетов по 10 байт.
func (l *link) readImage(kind byte, slot int) ([]byte, error) {
	limit, need := cfgMax/piece, cfgMin/piece
	if kind == kindLed {
		limit, need = ledSize/piece, ledSize/piece
	}
	got := make([]byte, limit*piece)
	seen := make([]bool, limit)
	for try := 0; try < 6; try++ {
		l.drain()
		if err := l.send([]byte{kind, byte(slot)}); err != nil {
			return nil, err
		}
		pause := 500 * time.Millisecond
		for {
			b := l.wait(pause, func(b []byte) bool { return b[15] == kind && int(b[3]) < limit && b[3] != 0xaa })
			if b == nil {
				break
			}
			copy(got[int(b[3])*piece:], b[5:15])
			seen[b[3]] = true
			pause = time.Duration(150+try*350) * time.Millisecond // по радио ответы иногда идут с паузами
		}
		n := 0
		for n < limit && seen[n] {
			n++
		}
		whole := n >= need
		for i := n; i < limit; i++ {
			whole = whole && !seen[i] // дыра в середине: читаем ещё раз
		}
		if whole {
			return got[:n*piece], nil
		}
	}
	for _, s := range seen {
		if s {
			return nil, errors.New("Часть настроек не дошла. Поднесите геймпад ближе или подключите кабель и прочитайте ещё раз.")
		}
	}
	return nil, errSilent
}

// writeImage отправляет образ целиком. Следующий пакет уходит после подтверждения прошлого.
func (l *link) writeImage(kind byte, slot int, data []byte) error {
	n := len(data) / piece
	start := []byte{0xea, byte(n), 0xa0, byte(slot)}
	op, ack := byte(0x22), func(b []byte) bool { return b[15] == ackCfg }
	if kind == kindLed {
		start, op, ack = []byte{0xe7, byte(slot), byte(n)}, 0x33, func(b []byte) bool { return b[15] == ackLed || b[15] == ackLed2 }
	}
	frames := [][]byte{start}
	for i := 0; i < n; i++ {
		f := append([]byte{op}, data[i*piece:(i+1)*piece]...)
		frames = append(frames, append(f, 0xa0, byte(i)))
	}
	l.drain()
	for i, f := range frames {
		done := false
		wait, tries := 120*time.Millisecond, 6
		if i == 0 {
			wait, tries = startWait, 2 // геймпад может ещё применять прошлую запись
		}
		for try := 0; try < tries && !done; try++ {
			if err := l.send(f); err != nil {
				return err
			}
			// На последний пакет ответ приходит не всегда: итог покажет проверочное чтение.
			done = l.wait(wait, func(b []byte) bool { return ack(b) && int(b[3]) >= i }) != nil || i == n
		}
		if !done {
			if i == 0 {
				return errors.New("Геймпад не начал запись. Настройки в нём не изменились.")
			}
			return errBroken
		}
	}
	return nil
}

var errBroken = errors.New("Запись прервалась. Нажмите «Записать» ещё раз или верните копию на странице «Профили и копии».")

// version3: образ третьей версии. Порядок двух байт версии у Space Station бывает разным.
func version3(b []byte) bool {
	return len(b) >= cfgMin && (b[1] == 3 && b[0] < 3 || b[0] == 3 && b[1] < 3)
}

// commit просит геймпад сохранить записанное в постоянную память: без этого правки живут до выключения.
func (l *link) commit(id uint16) error {
	l.drain()
	// Отправляем один раз: каждая такая команда пишет постоянную память.
	if err := l.send(signed(0x50, 3, byte(id>>8), byte(id))); err != nil {
		return err
	}
	if b := l.wait(saveWait, func(b []byte) bool { return b[3] == 0x50 && b[4] == 3 }); b != nil && b[5] == 1 {
		return nil
	}
	return errors.New("Геймпад не подтвердил постоянное сохранение. Проверьте, остаётся ли профиль после выключения геймпада.")
}

// keep записывает профиль так, чтобы он пережил выключение. Настройки и подсветка лежат в одном секторе
// флеша, и стирает его только запись настроек. Подсветка пишется поверх без стирания, и от старой и новой
// остаётся побитовое «и»: после выключения лампы тускнеют или гаснут. А запись одних настроек стирает
// подсветку. Поэтому пишем всегда вместе и в этом порядке, как Space Station.
func (l *link) keep(slot int, cfg, led []byte) error {
	if err := l.store(kindCfg, slot, cfg); err != nil {
		return err
	}
	time.Sleep(keepWait) // геймпад стирает сектор после ответа на последний кусок
	return l.store(kindLed, slot, led)
}

// store записывает образ и сверяет его с тем, что геймпад отдаёт обратно.
func (l *link) store(kind byte, slot int, data []byte) error {
	var err error
	for range 3 {
		if err = l.writeImage(kind, slot, data); err != nil && err != errBroken {
			return err
		}
		time.Sleep(200 * time.Millisecond)
		back, rerr := l.readImage(kind, slot)
		// После записи подсветки геймпад молчит до четырёх секунд: ждём, а не пишем заново.
		for k := 0; k < 3 && rerr == errSilent; k++ {
			back, rerr = l.readImage(kind, slot)
		}
		if rerr == nil && len(back) >= len(data) && bytes.Equal(back[:len(data)], data) {
			return nil
		}
		if err == nil {
			err = errors.New("Геймпад сохранил не то, что ему отправили. Верните копию на странице «Профили и копии».")
		}
	}
	return err
}

type padSet struct {
	Sleep int  `json:"sleep"` // минут, 0 — не засыпать
	Quick bool `json:"quick"` // смена профиля кнопками Select и A/B/X/Y
}

func (l *link) settings() (s padSet, err error) {
	b, err := l.ask(250*time.Millisecond, signed(0xf2, 3), func(b []byte) bool { return b[3] == 0xf2 && (b[4] == 3 || b[4] == 4) })
	if err != nil {
		return s, err
	}
	s = padSet{int(b[5]), b[6] == 1}
	if s.Sleep == 255 {
		s.Sleep = 15
	}
	return s, nil
}

func (l *link) setSettings(s padSet) (padSet, error) {
	was, err := l.settings()
	if err != nil {
		return was, err
	}
	if s.Sleep != was.Sleep {
		if err := l.send(signed(0xf2, 2, byte(min(max(s.Sleep, 0), 240)))); err != nil {
			return was, err
		}
		time.Sleep(80 * time.Millisecond)
	}
	if s.Quick != was.Quick {
		v := byte(0)
		if s.Quick {
			v = 1
		}
		if err := l.send(signed(0xfa, 0xa2, v)); err != nil {
			return was, err
		}
		time.Sleep(80 * time.Millisecond)
	}
	return l.settings()
}

// calibrate: true начинает калибровку стиков и курков, false заканчивает.
func (l *link) calibrate(on bool) error {
	v := byte(2)
	if on {
		v = 1
	}
	return l.send(signed(0xe2, v))
}
