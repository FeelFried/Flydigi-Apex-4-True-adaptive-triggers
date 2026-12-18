package main

import "time"

// После смены подсветки геймпад иногда на мгновение замирает сам, и запретить это ему нельзя.
// По желанию игрока меняем цвет, только когда он столько времени не трогает управление.
const handsOff = 400 * time.Millisecond

// busyHands — на геймпаде что-то нажато или отклонено. b — отчёт до профиля.
func busyHands(b []byte) bool {
	if len(b) < 31 {
		return false
	}
	if b[7]&0x3c != 0 || b[8]&8 != 0 || b[9] != 0 || b[10] != 0 || b[23] > 12 || b[24] > 12 {
		return true
	}
	for _, i := range [...]int{17, 19, 21, 22} {
		if d := int(b[i]) - 127; d > 20 || d < -20 {
			return true
		}
	}
	return false
}

// stalls следит за паузами в отчётах: в журнал попадают только заметные, вместе с тем, что было перед ними.
type stalls struct {
	lit    time.Duration // когда последний раз меняли подсветку
	logged time.Duration
}

func (s *stalls) note(gap, now time.Duration) {
	if gap < 100*time.Millisecond || now-s.logged < time.Second {
		return
	}
	s.logged = now
	if since := now - gap - s.lit; s.lit != 0 && since < 20*time.Second {
		logf("отчёты геймпада пропадали на %d мс, через %d мс после смены подсветки", gap/time.Millisecond, since/time.Millisecond)
		return
	}
	logf("отчёты геймпада пропадали на %d мс, подсветку не трогали", gap/time.Millisecond)
}
