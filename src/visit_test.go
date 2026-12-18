package main

import (
	"testing"
	"time"
)

func TestVisit(t *testing.T) {
	const s = time.Second
	v := &visit{}
	v.enter(true)
	if v.leave(0, false); v.on || v.over(9*s, false) {
		t.Fatal("геймпад уже был в DInput, возвращать его не нам")
	}
	v.enter(false)
	if !v.on || v.over(99*s, false) {
		t.Fatal("операция ещё идёт")
	}
	v.leave(100*s, false)
	v.enter(true) // следующая операция успела начаться
	if v.over(200*s, false) {
		t.Fatal("вторая операция ещё идёт")
	}
	v.leave(200*s, true)
	if v.over(300*s, false) {
		t.Fatal("калибровка не закончена")
	}
	v.enter(true)
	v.leave(300*s, false)
	if v.over(301*s, false) || !v.over(302*s, false) || v.on {
		t.Fatal("пора вернуться")
	}
	v.enter(false)
	if !v.over(0, true) || v.on {
		t.Fatal("включили триггеры: заход больше не нужен")
	}
	if v.leave(0, false); v.busy != 0 {
		t.Fatal(v.busy)
	}
}
