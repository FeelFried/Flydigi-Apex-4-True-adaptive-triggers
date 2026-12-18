package main

import (
	"math"
	"time"
)

// Мигание из игры. Сам геймпад часто менять цвет не может, зато умеет крутить по кругу готовые цвета.
// Поэтому ищем в цветах игры повторяющийся ритм и отдаём геймпаду один его круг: мигалку, дыхание, радугу.

const (
	turns     = 20 // на сколько мгновений делим круг игры
	grid      = 20 * time.Millisecond
	flashKeep = 13 * time.Second
	minTurn   = 200 * time.Millisecond
	maxTurn   = 6 * time.Second
)

type loopLook struct {
	turn  time.Duration // за сколько проходит весь круг
	units [turns][3]byte
}

type shade struct {
	at time.Duration
	c  [3]byte
}

func apart(a, b [3]byte) (n int) {
	for i := range a {
		n += max(int(a[i])-int(b[i]), int(b[i])-int(a[i]))
	}
	return
}

// rhythm ищет повтор в цветах, которые игра присылала до now. Каждая запись — новый цвет и время его начала.
func rhythm(h []shade, now time.Duration) (l loopLook, ok bool) {
	if len(h) < 4 || now-h[len(h)-1].at > maxTurn/2 {
		return
	}
	n := min(int((now-h[0].at)/grid), int(flashKeep/grid))
	x := make([][3]byte, n) // x[0] — самый свежий
	for i, k := 0, len(h)-1; i < n; i++ {
		for k > 0 && h[k].at > now-time.Duration(i)*grid {
			k--
		}
		x[i] = h[k].c
	}
	miss := func(lag int) float64 { // 0 — точный повтор, около 1 — никакого сходства
		w := max(lag, 100)
		if w+lag > n {
			return -1
		}
		var mean [3]int
		for _, c := range x[:w] {
			for j, v := range c {
				mean[j] += int(v)
			}
		}
		m := [3]byte{byte(mean[0] / w), byte(mean[1] / w), byte(mean[2] / w)}
		diff, swing := 0, 0
		for i := range w {
			diff += apart(x[i], x[i+lag])
			swing += apart(x[i], m)
		}
		if swing < w*20 { // почти ровный цвет
			return -1
		}
		return float64(diff) / float64(swing)
	}
	best, low, away := 0, 0.3, false
	for lag := 1; lag <= int(maxTurn/grid); lag++ {
		v := miss(lag)
		if v < 0 {
			break
		}
		// Соседние мгновения похожи всегда, поэтому сначала цвет должен уйти, а потом вернуться.
		away = away || v > 0.6
		if away && lag >= int(minTurn/grid) && v < low {
			best, low = lag, v
		} else if best > 0 && v > low+0.2 {
			break
		}
	}
	if best == 0 {
		return
	}
	// Начало круга выбираем так, чтобы цвета получились самыми чистыми, а не попали на смену.
	l.turn = time.Duration(best) * grid
	top := -1
	for o := range max(best/turns, 1) {
		var u [turns][3]byte
		sum := 0
		for i := range u {
			u[turns-1-i] = x[o+(2*i+1)*best/(2*turns)]
		}
		for i := range u {
			for j := range i {
				sum += apart(u[i], u[j])
			}
		}
		if sum > top {
			top, l.units = sum, u
		}
	}
	return l, true
}

// like — тот же круг, возможно, с другого места.
func (l loopLook) like(m loopLook) bool {
	if d := l.turn - m.turn; d > l.turn/6 || -d > l.turn/6 {
		return false
	}
	for r := range turns {
		sum := 0
		for i := range turns {
			sum += apart(l.units[i], m.units[(i+r)%turns])
		}
		if sum < turns*100 {
			return true
		}
	}
	return false
}

const ledUnits = 10 // столько цветов по кругу помещается в подсветку

type colorRun struct {
	c [3]byte
	n int // сколько мгновений из turns держится
}

func (r colorRun) dark() bool { return apart(r.c, [3]byte{}) < 30 }

// runs раскладывает круг на ровные цвета. Пусто — цвет меняется плавно, это радуга или дыхание самой игры.
func (l loopLook) runs() (out []colorRun) {
	from := -1 // начинаем со смены цвета, чтобы не разрезать цвет пополам
	for i := range turns {
		if apart(l.units[i], l.units[(i+turns-1)%turns]) > 60 {
			from = i
			break
		}
	}
	if from < 0 {
		return nil
	}
	kept := 0
	for i := 0; i < turns; {
		r := colorRun{c: l.units[(from+i)%turns]}
		for ; i < turns && apart(l.units[(from+i)%turns], r.c) <= 60; i++ {
			r.n++
		}
		if r.n > 1 { // одно мгновение — это промежуточный цвет на смене
			out, kept = append(out, r), kept+r.n
		}
	}
	if len(out) < 2 || len(out) > ledUnits/2 || kept < turns*8/10 {
		return nil
	}
	return out
}

// blink раскладывает один круг мигалки на size цветов геймпада. Между соседними цветами ставит чёрный, как
// «дыхание» в самой прошивке: иначе геймпад перетекает из цвета в цвет через смесь, например через фиолетовый.
func blink(rs []colorRun, size int) (u [][3]byte) {
	gap := func(i int) bool { return !rs[i].dark() && !rs[(i+1)%len(rs)].dark() }
	n, free := make([]int, len(rs)), size-len(rs)
	for i := range rs {
		n[i] = 1
		if gap(i) {
			free--
		}
	}
	if free < 0 {
		return nil
	}
	for ; free > 0; free-- { // каждый следующий — тому, кому больше всего недодали
		best := 0
		for i, r := range rs {
			if r.n*n[best] > rs[best].n*n[i] {
				best = i
			}
		}
		n[best]++
	}
	for i, r := range rs {
		for range n[i] {
			u = append(u, r.c)
		}
		if gap(i) {
			u = append(u, [3]byte{})
		}
	}
	return u
}

// plan подбирает анимацию под ритм игры: время цикла t и цвета по кругу, не больше десяти. Быстрее геймпад крутит
// с меньшим t, а если не успевает и так — кладём в его круг несколько кругов игры.
// one и three — измеренная длина полного круга из десяти цветов в мс при t = 1 и 3.
func plan(l loopLook, one, three int) (t int, units [][3]byte) {
	// На Apex 4 единица t — это около 0,1 с на каждый цвет. Если замер заметно меньше, то она задаёт весь круг сразу.
	each := three-one > 1700
	want, best, rs := float64(l.turn/time.Millisecond), math.Inf(1), l.runs()
	for q := 1; q <= 100; q++ {
		whole := float64(one) + float64((q-1)*(three-one))/2
		try := func(u [][3]byte, laps int) {
			turn := whole / float64(laps)
			if each {
				turn = turn * float64(len(u)) / ledUnits
			}
			if cost := math.Abs(math.Log(turn/want)) + 0.03*float64(laps+q); cost < best {
				best, t, units = cost, q, u
			}
		}
		if rs == nil {
			for m := 1; m <= ledUnits/2; m++ {
				u := make([][3]byte, ledUnits)
				for i := range u {
					u[i] = l.units[(2*i+1)*m*turns/(2*ledUnits)%turns]
				}
				try(u, m)
			}
			continue
		}
		for size := 2; size <= ledUnits; size++ {
			one := blink(rs, size)
			var u [][3]byte
			for m := 1; one != nil && m*size <= ledUnits; m++ {
				u = append(u[:len(u):len(u)], one...)
				try(u, m)
			}
		}
	}
	return
}

// looped делает из подсветки профиля анимацию; t — время цикла, units — цвета по кругу.
func looped(was []byte, units [][3]byte, bright, t, tick int) []byte {
	b := append([]byte{}, was...)
	if bright > 1 {
		bright -= tick & 1 // заголовок должен меняться, иначе новые цвета не загорятся
	}
	b[2], b[3], b[4], b[ledTime], b[ledBright], b[7], b[ledMode] = 0, 0, byte(len(units)-1), byte(t), byte(bright), 4, 3
	for g := range 4 {
		clear(b[20+g*30 : 50+g*30])
		for u, c := range units {
			for i, v := range c {
				b[20+g*30+u*3+i] = percent(v)
			}
		}
	}
	copy(b[ledSize-len(ledMark):], ledMark)
	return b
}

func police() (l loopLook) {
	for i := range l.units {
		l.units[i] = [3]byte{255, 0, 0}
		if i >= turns/2 {
			l.units[i] = [3]byte{0, 0, 255}
		}
	}
	return
}
