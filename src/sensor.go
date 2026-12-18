package main

import (
	"errors"
	"time"
)

// У многих Apex 4 датчики молчат, пока не включён гироскоп самого геймпада (кнопка с кружком
// рядом с Home). В отчётах при этом стоят последние показания, и их нельзя принимать за поворот.

var motionAt = [...]int{11, 12, 13, 14, 15, 16, 18, 20, 26, 27, 29, 30}

type sensors struct {
	was     [len(motionAt)]byte
	changed time.Duration
	count   int // сколько раз показания менялись
	seen    bool
}

// look запоминает отчёт и говорит, живы ли датчики. Живой датчик всегда немного шумит.
func (s *sensors) look(b []byte, now time.Duration) bool {
	if len(b) < 31 || b[0] != 4 || b[1] != 0xfe {
		return s.awake(now)
	}
	var v [len(motionAt)]byte
	for i, k := range motionAt {
		v[i] = b[k]
	}
	if s.seen && v != s.was {
		s.changed = now
		s.count++
	}
	s.was, s.seen = v, true
	return s.awake(now)
}

// asleep — молчат долго: спокойно лежащий геймпад тоже подолгу шлёт одно и то же.
func (s *sensors) asleep(now time.Duration) bool {
	return s.count == 0 || now-s.changed > 5*time.Second
}

func (s *sensors) awake(now time.Duration) bool {
	return s.count > 0 && now-s.changed < 300*time.Millisecond
}

// still убирает из отчёта застывший поворот; ускорение остаётся, чтобы игра знала, где низ.
func still(b []byte) []byte {
	b = append([]byte{}, b...)
	for _, k := range motionAt[6:] {
		if k < len(b) {
			b[k] = 0
		}
	}
	return b
}

// Способы разбудить датчики: все команды Space Station сама шлёт этому геймпаду, в память они не пишутся.
var wakeOn = [4][][]byte{1: {{0xEE, 1}}, 2: {{0x10, 1, 1, 1}}, 3: {{0x10, 1, 1, 1}, {0xE8, 1, 1}}}
var wakeOff = [4][][]byte{1: {{0xEE, 0}}, 2: {{0x10, 0, 0, 0}}, 3: {{0xE8, 1, 0}, {0x10, 0, 0, 0}}}

// wake пробует способы по очереди, пока count — счётчик изменений датчиков — не начнёт расти.
// Возвращает номер способа, 0 — датчики и так работали.
func wake(send func([]byte) error, count func() int, sleep func(time.Duration), note func(string, ...any)) (int, error) {
	alive := func() bool {
		sleep(500 * time.Millisecond) // даём команде подействовать
		n := count()
		sleep(1200 * time.Millisecond)
		n = count() - n
		note("датчики: изменений %d", n)
		return n > 10
	}
	if alive() {
		return 0, nil
	}
	for _, m := range [...]int{3, 1, 2} { // на проверенном Apex 4 сработал только третий
		note("датчики: способ %d", m)
		for _, f := range wakeOn[m] {
			if err := send(f); err != nil {
				return -1, err
			}
			sleep(40 * time.Millisecond)
		}
		if alive() {
			return m, nil
		}
		for _, f := range wakeOff[m] {
			send(f)
			sleep(40 * time.Millisecond)
		}
	}
	return -1, errors.New("Геймпад не включил датчики по команде. Нажмите на нём кнопку с кружком рядом с Home")
}
