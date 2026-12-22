package main

import (
	"time"
)

// Подсветка по командам игры. Команда 0xE7 пишет цвет и во флеш, причём поверх старого, без стирания,
// поэтому, когда игра закончилась, профиль записываем заново вместе с настройками (heal).
//
// С прошивки 6.8.3.7 работает запись без флеша: 0xE6, начало, число кусков, пустой, слот. Проверено на Apex 4
// через приёмник: отчёты замирают не больше чем на 11 мс. На 6.8.3.5 данные доходят до памяти, но лампы не
// меняются, поэтому там остаётся 0xE7, и только по кабелю.
const (
	ramFw  = 0x6837
	ackRAM = 0xef
)

// ramFrames — та же запись, что lightFrames, но без флеша.
func ramFrames(slot int, image []byte) [][]byte {
	out := lightFrames(1, slot, image)
	out[0] = []byte{0xe6, 0, ledSize / piece, 0xa0, byte(slot)}
	return out
}

// Проверено на Apex 4 (прошивка 6.8.3.7 и близкие, приёмник):
//   - короткая запись 0xE7 лампы не меняет, 0xE6 раньше пробовали с неверным порядком байт (см. ram.go); прямую команду 0xE0 в ранних пробах
//     лампы тоже будто не слушались, но по прошивке она меняет цвет без записи во флеш (способы 4 и 5);
//   - полная запись меняет, но на ней геймпад спотыкается и выключает датчики, поэтому за плавными
//     переливами не гонимся, а ждём, пока цвет установится;
//   - новый цвет загорается, только если изменился и заголовок, поэтому чередуем в нём «время цикла»:
//     для ровного цвета оно ничего не значит;
//   - если во время молчания слать начало записи повторно, геймпад застревает в ожидании данных.
const (
	ledTime, ledBright, ledMode = 5, 6, 8
)

// ledMark в хвосте, который на четырёх лампах ни на что не влияет: так узнаём свою подсветку.
var ledMark = []byte{1, 2, 3}

func percent(v byte) byte { return byte((int(v)*100 + 127) / 255) }

// Способы: 1 — начало полной записи, но только нужные куски и последний, 3 — все куски. Второй был
// в прошлых сборках и не сработал.

// Способы 4 и 5 — прямая команда цвета 0xE0. По разбору прошивки она кладёт цвет в рабочую память
// и отдаёт его чипу ламп, а во флеш не пишет. Именно запись во флеш, на время которой прошивка
// выключает прерывания, и подвешивает геймпад. Какой масштаб цвета ждёт команда, неизвестно:
// 4 шлёт 0–255, 5 — 0–100, как в профиле. Проверено на геймпаде пользователя (прошивка 6.8.3.5,
// приёмник): ни тот, ни другой лампы не меняют. Команда принимается, но, видимо, нужно ещё какое-то
// условие в прошивке. Поэтому настройки 4 и 5 не принимаются, а код оставлен для будущих проб.
func flashFree(way int) bool { return way == 4 || way == 5 }

func directFrame(way int, c [3]byte, bright int) []byte {
	f := []byte{0xe0, 0, 0, 0}
	for i, v := range c {
		v = byte(int(v) * bright / 100)
		if way == 5 {
			v = percent(v)
		}
		f[1+i] = v
	}
	return f
}

// steady делает из подсветки профиля ровный цвет; яркость в процентах, tick меняет заголовок.
func steady(was []byte, c [3]byte, bright, tick int) []byte {
	b := append([]byte{}, was...)
	b[2], b[3], b[4], b[7], b[ledBright], b[ledMode] = 0, 0, 0, 4, byte(bright), 5
	if b[ledTime] = byte(20 + tick%2); b[ledTime] == was[ledTime] {
		b[ledTime] = 30
	}
	if c == [3]byte{} {
		b[ledMode] = 6
	}
	for g := range 4 {
		for i, v := range c {
			b[20+g*30+i] = percent(v)
		}
	}
	copy(b[ledSize-len(ledMark):], ledMark)
	return b
}

// lightFrames — запись подсветки: первый кадр начинает её, дальше куски с номерами.
func lightFrames(way, slot int, image []byte) [][]byte {
	all := ledFrames(slot, image)
	if way == 3 {
		return all
	}
	out := all[:1:1]
	need := []int{0, 2, 5, 8, 11} // ровному цвету хватает первого у каждой лампы
	if !ours(image) {
		need = []int{0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13} // возвращаем профиль: всё, что могли закрасить
	} else if image[ledMode] == 3 {
		need = []int{0, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13}
	}
	for _, i := range append(need, ledSize/piece-1) {
		out = append(out, all[1+i])
	}
	return out
}

// ours узнаёт подсветку, которую поставила сама программа. Прошлые сборки помечали ровный цвет временем цикла.
func ours(b []byte) bool {
	return len(b) == ledSize && string(b[ledSize-len(ledMark):]) == string(ledMark) || len(b) == ledSize && b[2]|b[3]|b[4] == 0 && (b[ledMode] == 5 || b[ledMode] == 6) && (b[ledTime] == 20 || b[ledTime] == 21 || b[ledTime] == 30)
}

func ledFrames(slot int, image []byte) [][]byte {
	n := len(image) / piece
	out := [][]byte{{0xe7, byte(slot), byte(n)}}
	for i := range n {
		f := append([]byte{0x33}, image[i*piece:(i+1)*piece]...)
		out = append(out, append(f, 0xa0, byte(i)))
	}
	return out
}

// worn узнаёт подсветку, которую цвет игры испортил во флеше: от прежней остались не все биты, а новых нет.
func worn(led, old []byte) bool {
	if len(led) != len(old) {
		return false
	}
	less := false
	for i := range led {
		if led[i]&^old[i] != 0 {
			return false
		}
		less = less || led[i] != old[i]
	}
	return less
}

// painter решает, когда слать цвет.
type painter struct {
	want, sent, calm [3]byte // calm — цвет, от которого отсчитываем спокойствие
	have, lit        bool
	bright           int
	fails            int
	since            time.Duration
	every            time.Duration // отдых между записями, задаёт человек; 0 — как lightEvery
	last, until      time.Duration // когда писали и до какого времени отдыхаем после неудачи
	loops            bool          // мигание настроено: повторы отдаём геймпаду анимацией
	wired            bool          // геймпад на кабеле: запись дешёвая, цвет можно менять часто
	ram              bool          // пишем без флеша, цвет можно повторять
	echo             int           // сколько раз ещё повторить ровный цвет
	seen             []shade       // последние цвета игры
	checked          time.Duration
	found            loopLook
	heard, rhythm    bool
	loop             *loopLook // какая анимация стоит сейчас
}

func near(a, b [3]byte) bool {
	for i := range a {
		if d := int(a[i]) - int(b[i]); d > 8 || d < -8 {
			return false
		}
	}
	return true
}

// ask запоминает цвет, который просит игра.
func (p *painter) ask(c [3]byte, now time.Duration) {
	if !p.have || !near(c, p.calm) {
		p.calm, p.since = c, now
	}
	if n := len(p.seen); n == 0 || p.seen[n-1].c != c {
		if n > 400 && now-p.seen[0].at > flashKeep || n > 5000 {
			p.seen = append([]shade{}, p.seen[n/4:]...)
		}
		p.seen = append(p.seen, shade{now, c})
	}
	p.want, p.have = c, true
}

const (
	// После смены цвета геймпад ещё занят: обычно секунд пять, но один раз не ответил и через десять. Следующая запись в это время проходит плохо:
	// он замолкает, и управление пропадает. Одиночные записи незаметны, поэтому держим между ними запас.
	lightEvery = 15 * time.Second
	lightCalm  = 1500 * time.Millisecond // мигалка и радуга столько на одном цвете не стоят
	// По кабелю всё иначе. Запись во флеш та же, но рвётся на ней не геймпад, а радиоканал: через
	// приёмник связь на это время теряет синхронизацию, и командный канал выпадает на секунды.
	// По кабелю радио в цепочке нет — проверено на Apex 4: 22 записи подряд по 22–72 мс, ни одного
	// отказа, а две записи с разницей 262 мс прошли обе. Поэтому цвет шлём почти как просит игра.
	wiredEvery = 300 * time.Millisecond
	// Через приёмник без флеша: с шагом в две секунды прошли все цвета, а с шагом 0,7 с третий подряд
	// заставил геймпад замолчать на три секунды. Стики при этом живы, но вибрация и курки ждут.
	radioEvery = 2 * time.Second
	wiredCalm  = 150 * time.Millisecond
)

// Геймпад подтверждает запись, как только данные у него в памяти, а лампам отдаёт их отдельно, и иногда
// новый цвет до них не доходит: игра уже просит ровный синий, а лампы крутят прошлую мигалку. Узнать об этом
// нельзя, поэтому ровный цвет повторяем с другим заголовком. Флеш при этом не изнашивается.
const (
	echoes    = 2
	echoAfter = 2500 * time.Millisecond
)

// still — сколько цвет должен стоять, чтобы мигалка считалась законченной.
func (p *painter) still() time.Duration { return min(p.found.turn+300*time.Millisecond, maxTurn/2) }

// calmFor — сколько цвет должен постоять, прежде чем его писать.
func (p *painter) calmFor() time.Duration {
	if p.wired {
		return wiredCalm
	}
	return lightCalm
}

// due говорит, пора ли писать и какой цвет.
// quiet — можно писать прямо сейчас.
func (p *painter) due(now time.Duration, bright int, quiet bool) ([3]byte, bool) {
	if p.loops && p.have && now-p.checked >= 500*time.Millisecond {
		p.checked = now
		l, ok := rhythm(p.seen, now)
		p.rhythm = ok && p.heard && l.like(p.found) // верим, когда услышали дважды подряд
		p.found, p.heard = l, ok
	}
	if p.loops && p.rhythm && now-p.since < p.still() {
		if p.lit && p.loop != nil && p.bright == bright && p.loop.like(p.found) || p.resting(now) {
			return p.want, false
		}
		if !quiet {
			return p.want, false
		}
		l := p.found
		p.loop, p.lit, p.bright, p.last = &l, true, bright, now
		return p.want, true
	}
	if p.ram && p.echo > 0 && quiet && p.have && p.lit && p.loop == nil && near(p.want, p.sent) && p.bright == bright && !p.resting(now) && now-p.last >= echoAfter {
		p.echo--
		p.last = now
		return p.want, true
	}
	if !p.have || p.lit && p.loop == nil && near(p.want, p.sent) && p.bright == bright || p.resting(now) || now-p.since < p.calmFor() {
		return p.want, false
	}
	if !quiet {
		return p.want, false
	}
	p.sent, p.lit, p.bright, p.loop, p.echo = p.want, true, bright, nil, echoes
	p.last = now
	return p.want, true
}

// resting — геймпад ещё занят прошлой записью.
func (p *painter) resting(now time.Duration) bool {
	every := p.every
	if every == 0 {
		every = lightEvery
		if p.wired {
			every = wiredEvery
		}
	}
	return p.last != 0 && now < p.last+every || now < p.until
}

// done запоминает, чем кончилась запись. После неудачи отдыхаем всё дольше: каждая стоит игроку управления.
func (p *painter) done(ok bool, now time.Duration) {
	p.last = now
	if ok {
		p.fails, p.until = 0, 0
		return
	}
	p.lit = false
	rest := 30 * time.Second
	if p.every > 0 {
		rest = min(max(2*p.every, 5*time.Second), rest) // человек просил чаще — и отдых короче
	}
	p.until = now + rest<<min(p.fails, 3)
	p.fails++
}

// put шлёт одну запись. Начало отправляем один раз и терпеливо ждём ответа: повтор во время молчания
// оставляет геймпад ждать данных, и он перестаёт слышать всё остальное.
func (l *link) put(frames [][]byte, patience time.Duration) bool {
	l.drain()
	ack := func(i int) func([]byte) bool {
		if i > 0 {
			i = int(frames[i][12]) + 1 // номер куска, а не кадра
		}
		return func(b []byte) bool {
			return (b[15] == ackLed || b[15] == ackLed2 || i == 0 && b[15] == ackRAM) && (i == 0 || int(b[3]) >= i && b[3] != 0xff)
		}
	}
	for i, f := range frames {
		wait, tries := 120*time.Millisecond, 4
		if i == 0 {
			wait, tries = patience, 1
		}
		ok := false
		for try := 0; try < tries && !ok; try++ {
			if l.send(f) != nil {
				return false
			}
			ok = l.wait(wait, ack(i)) != nil
		}
		if !ok && i < len(frames)-1 { // на последний кусок ответ приходит не всегда
			return false
		}
	}
	return true
}

// deaf ждёт, пока геймпад снова начнёт отвечать, и говорит, сколько это заняло.
func (l *link) deaf(limit time.Duration) time.Duration {
	t0 := mono()
	for mono()-t0 < limit {
		l.drain()
		if l.send([]byte{0xeb, 0xa0}) != nil {
			break
		}
		if l.wait(250*time.Millisecond, func(b []byte) bool { return b[3] == 0xaa && b[4] == 0xac }) != nil {
			break
		}
	}
	return mono() - t0
}
