package main

import "time"

// visit — короткий заход в DInput: геймпад в режиме Xbox, а окну нужно прочитать или записать профиль.
// В режиме Xbox ответы геймпада Windows отдаёт только администратору, поэтому профиль меняем в DInput,
// а потом возвращаем геймпад играм.
type visit struct {
	on    bool
	busy  int // сколько операций идёт
	stay  bool
	until time.Duration
}

const linger = 1500 * time.Millisecond // вдруг сразу понадобится ещё одна операция

func (v *visit) enter(havePad bool) {
	if v.busy++; !havePad {
		v.on = true
	}
}

// leave заканчивает операцию; stay — остаться в DInput, потому что у неё будет продолжение.
func (v *visit) leave(now time.Duration, stay bool) {
	v.busy--
	v.stay, v.until = stay, now+linger
}

// over говорит, что заход закончен. needed — DInput теперь нужен и без нас.
func (v *visit) over(now time.Duration, needed bool) bool {
	if !v.on || !needed && (v.busy > 0 || v.stay || now < v.until) {
		return false
	}
	v.on, v.stay = false, false
	return true
}
