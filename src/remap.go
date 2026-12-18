package main

import (
	"math"
	"time"
)

// В служебных отчётах DInput геймпад шлёт кнопки и стики как есть, без своего профиля: проверено
// на Apex 4 и с включёнными датчиками, и без них. Здесь профиль выполняет программа. Разметка та же, что в ui/codec.js.

const (
	cfgKey, cfgJoy, cfgTrg, cfgMac = 13, 109, 123, 230
	cfgMacLen                      = 538
	keyLT, keyRT                   = 12, 13
	padKeys                        = 16 // обычные кнопки; дальше M1–M4
)

const (
	actSelf = iota
	actPad
	actTurbo
	actMacro
	actOff
)

type keyAct struct {
	kind, to, rate int
	toggle         bool
}

type macroStep struct {
	t    time.Duration
	btn  int
	down bool
}

type macro struct {
	how   int // 1 один раз, 2 по кругу с переключением, 3 пока держу
	steps []macroStep
}

type stickCurve struct{ zero, x0, y0, x1, y1 float64 }

// profile — то, что в профиле относится к кнопкам, стикам и ходу курков.
type profile struct {
	keys   [keyCount]keyAct
	macros [keyCount]*macro
	stick  [2]stickCurve
	stroke [2][2]int

	// состояние
	was   uint32
	since [keyCount]time.Duration // когда кнопка нажата или макрос запущен
	run   [keyCount]bool          // турбо или макрос сейчас работает
	echo  int                     // сколько раз подряд геймпад сам выполнил назначение
	watch int                     // какую кнопку проверяем, плюс один
	until time.Duration
	Own   bool // этот геймпад применяет профиль сам, нам вмешиваться нельзя
}

// softKey переводит номер кнопки из профиля в номер из softBits.
func softKey(i int) int {
	switch {
	case i >= 0 && i < padKeys:
		return i
	case i >= 18 && i < 22:
		return i - 2
	}
	return -1
}

func parseProfile(b []byte) *profile {
	if len(b) < cfgMac+cfgMacLen || !version3(b) {
		return nil
	}
	p := &profile{}
	for i := range 22 {
		k := softKey(i)
		if k < 0 {
			continue
		}
		m, tt, t := int(b[cfgKey+i*3]), b[cfgKey+i*3+1], int(b[cfgKey+i*3+2])
		a := keyAct{to: k}
		if m < 32 {
			a.to = softKey(m)
		}
		switch {
		case m == 32:
			a.kind = actMacro
		case m == 254 || a.to < 0:
			a.kind = actOff
		case t > 0:
			a.kind, a.rate, a.toggle = actTurbo, min(t, 30), tt == 2
		case a.to != k:
			a.kind = actPad
		}
		p.keys[k] = a
	}
	for s := range p.stick {
		c := b[cfgJoy+s*7:]
		z := float64(c[1])
		p.stick[s] = stickCurve{z, max(z, float64(c[2])), float64(c[3]), float64(c[4]), float64(c[5])}
		t := b[cfgTrg+s*7:]
		p.stroke[s] = [2]int{int(t[1]), int(t[6])}
	}
	a := b[cfgMac : cfgMac+cfgMacLen]
	for i := 0; a[0] <= 5 && i < int(a[0]); i++ {
		o := 6 + int(a[1+i])*4
		if o+4 > len(a) {
			break
		}
		m := &macro{how: int(a[o+3])}
		n := min(int(a[o+1])|int(a[o+2])<<8, (len(a)-o-4)/4)
		for q := a[o+4:]; n > 0; n, q = n-1, q[4:] {
			m.steps = append(m.steps, macroStep{time.Duration(int(q[0])|int(q[1])<<8) * 10 * time.Millisecond, softKey(int(q[2])), q[3] != 0})
		}
		if k := softKey(int(a[o])); k >= 0 && len(m.steps) > 0 {
			p.macros[k] = m
		}
	}
	return p
}

func (c stickCurve) at(m float64) float64 {
	line := func(x, xa, ya, xb, yb float64) float64 {
		if xb <= xa {
			return yb
		}
		return ya + (x-xa)*(yb-ya)/(xb-xa)
	}
	switch {
	case m <= c.zero:
		return 0
	case m < c.x0:
		return line(m, c.zero, 0, c.x0, c.y0)
	case m < c.x1:
		return line(m, c.x0, c.y0, c.x1, c.y1)
	}
	return c.y1
}

func (c stickCurve) plain() bool { return c.zero == 0 && c.x0 == c.y0 && c.x1 == 127 && c.y1 == 127 }

func (c stickCurve) apply(x, y byte) (byte, byte) {
	if c.plain() || c.x1 == 0 {
		return x, y
	}
	dx, dy := float64(x)-127, float64(y)-127
	m := min(math.Hypot(dx, dy), 127)
	if m < 1 {
		return x, y
	}
	k := c.at(m) / m
	to := func(d float64) byte { return byte(min(max(math.Round(127+d*k), 0), 255)) }
	return to(dx), to(dy)
}

func stroke(v byte, r [2]int) byte {
	if r[0] >= r[1] || r[0] == 0 && r[1] == 255 {
		return v
	}
	return byte(min(max((int(v)-r[0])*255/(r[1]-r[0]), 0), 255))
}

// check ловит прошивку, которая применяет профиль сама: нажали M1, а в отчёте сразу и её назначение.
// Три таких нажатия подряд — и программа перестаёт переназначать, иначе всё сработало бы дважды.
func (p *profile) check(held uint32, now time.Duration) {
	if p.watch > 0 {
		to := p.keys[p.watch-1].to
		if held>>to&1 != 0 {
			p.watch = 0
			if p.echo++; p.echo >= 3 {
				p.Own = true
			}
		} else if now > p.until {
			p.watch, p.echo = 0, 0
		}
		return
	}
	for k := padKeys; k < keyCount; k++ {
		a := p.keys[k]
		if a.kind == actPad && held>>k&1 != 0 && p.was>>k&1 == 0 && p.was>>a.to&1 == 0 {
			p.watch, p.until = k+1, now+30*time.Millisecond
			if held>>a.to&1 != 0 {
				p.check(held, now)
			}
			return
		}
	}
}

// apply возвращает отчёт таким, каким его прислал бы геймпад с работающим профилем.
func (p *profile) apply(src []byte, now time.Duration) []byte {
	held := keys(src)
	if p.check(held, now); p.Own {
		p.was = held
		return src
	}
	b := append([]byte{}, src...)
	trig := [2]byte{src[23], src[24]}
	var out uint32
	var lt [2]byte // сила курков на выходе
	push := func(k int, v byte) {
		switch {
		case k == keyLT || k == keyRT:
			lt[k-keyLT] = max(lt[k-keyLT], v)
		case k >= 0 && k < padKeys:
			out |= 1 << k
		}
	}
	for k := range keyCount {
		a, down := p.keys[k], held>>k&1 != 0
		hit := down && p.was>>k&1 == 0
		force := byte(255)
		isTrig := k == keyLT || k == keyRT
		if isTrig {
			force = stroke(trig[k-keyLT], p.stroke[k-keyLT])
		}
		switch a.kind {
		case actSelf:
			if isTrig {
				push(k, force) // без порога: лёгкое нажатие тоже видно игре
			} else if down && k < padKeys {
				push(k, 255)
			}
		case actPad:
			if isTrig && (a.to == keyLT || a.to == keyRT) {
				push(a.to, force)
			} else if down {
				push(a.to, 255)
			}
		case actTurbo:
			if hit {
				p.since[k] = now
				p.run[k] = !a.toggle || !p.run[k]
			}
			if !a.toggle && !down {
				p.run[k] = false
			}
			if half := time.Second / time.Duration(2*a.rate); p.run[k] && (now-p.since[k])/half%2 == 0 {
				push(a.to, 255)
			}
		case actMacro:
			m := p.macros[k]
			if m == nil {
				break
			}
			if hit {
				if p.run[k] = m.how != 2 || !p.run[k]; p.run[k] {
					p.since[k] = now
				}
			}
			if m.how == 3 && !down {
				p.run[k] = false
			}
			if !p.run[k] {
				break
			}
			at, end := now-p.since[k], m.steps[len(m.steps)-1].t
			if at > end {
				if m.how == 1 {
					p.run[k] = false
					break
				}
				end = max(end, 20*time.Millisecond)
				p.since[k] += at / end * end
				at %= end
			}
			var on uint32
			for _, s := range m.steps {
				if s.t <= at && s.btn >= 0 {
					if on &^= 1 << s.btn; s.down {
						on |= 1 << s.btn
					}
				}
			}
			for i := range padKeys {
				if on>>i&1 != 0 {
					push(i, 255)
				}
			}
		}
	}
	p.was = held
	for k := range keyCount {
		at, bit := softBits[k][0], softBits[k][1]
		if bit == 0 || k >= padKeys && p.keys[k].kind == actSelf {
			continue // курки ниже; свободные M1–M4 остаются для настроек программы
		}
		if b[at] &^= bit; out>>k&1 != 0 {
			b[at] |= bit
		}
	}
	b[23], b[24] = lt[0], lt[1]
	b[17], b[19] = p.stick[0].apply(b[17], b[19])
	b[21], b[22] = p.stick[1].apply(b[21], b[22])
	return b
}
