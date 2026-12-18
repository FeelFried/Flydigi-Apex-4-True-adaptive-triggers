package main

import "math"

// Вибрация DualSense приходит звуком: третий и четвёртый каналы — левая и правая катушка.
// Здесь звук превращается в силу двух обычных моторов.

const hapRate = 48000

// band следит за громкостью одной полосы.
type band struct {
	env, slow float64
	hold      int
	kick      int
	open      bool
}

// Haptic хранит состояние фильтров между порциями звука.
type Haptic struct {
	dc   [2]float64
	low  [2][2]float64
	b    [2]band
	cfg  *Config
	L, R byte // сила за последнюю порцию
}

var (
	aDC   = 1 - math.Exp(-2*math.Pi*6/hapRate)
	aLow  = 1 - math.Exp(-2*math.Pi*110/hapRate)
	aRel  = math.Exp(-1.0 / (0.012 * hapRate))
	aSlow = 1 - math.Exp(-1.0/(0.06*hapRate))
)

const (
	holdN = hapRate * 14 / 1000 // держим пик, пока не пришла следующая полуволна
	kickN = hapRate * 30 / 1000
)

func (b *band) push(x float64) {
	if x = math.Abs(x); x >= b.env {
		// Резкое начало: сигнал вдвое громче недавнего.
		if x > 2*b.slow+0.02 && b.kick == 0 {
			b.kick = kickN
		}
		b.env, b.hold = x, holdN
	} else if b.hold > 0 {
		b.hold--
	} else {
		b.env *= aRel
	}
	b.slow += (b.env - b.slow) * aSlow
	if b.kick > 1 || b.kick == 1 && b.env < 1.5*b.slow+0.02 {
		b.kick-- // последнюю единицу держим, чтобы один удар не считался дважды
	}
}

// level переводит громкость 0–1 в силу мотора с учётом выбранного диапазона.
func (b *band) level(a float64, kick bool, c *Config) byte {
	a = min(a*float64(c.HapGain)/100, 1)
	gate := float64(c.HapGate) / 100
	if b.open {
		gate *= 0.7
	}
	if b.open = a > max(gate, 0.002); !b.open {
		return 0
	}
	v := (float64(c.HapMin) + float64(c.HapMax-c.HapMin)*a) * 2.55
	if kick {
		v += (255 - v) * float64(c.HapKick) / 100 * math.Sqrt(a)
	}
	return byte(min(max(v, 1), 255))
}

// feed принимает звук: 16 бит, четыре канала, 48 кГц.
func (h *Haptic) feed(p []byte) {
	var top [2]float64
	var kick [2]bool
	for ; len(p) >= 8; p = p[8:] {
		var x [2]float64
		for i := range x {
			v := float64(int16(uint16(p[4+2*i])|uint16(p[5+2*i])<<8)) / 32768
			h.dc[i] += (v - h.dc[i]) * aDC
			x[i] = v - h.dc[i]
			if h.cfg.HapSplit {
				h.low[i][0] += (x[i] - h.low[i][0]) * aLow
				h.low[i][1] += (h.low[i][0] - h.low[i][1]) * aLow
			}
		}
		if h.cfg.HapSplit {
			// Гул обеих сторон — тяжёлому левому мотору, остальное — лёгкому правому.
			lo := max(math.Abs(h.low[0][1]), math.Abs(h.low[1][1]))
			hi := max(math.Abs(x[0]-h.low[0][1]), math.Abs(x[1]-h.low[1][1]))
			x = [2]float64{lo, hi}
		}
		for i := range x {
			h.b[i].push(x[i])
			top[i] = max(top[i], h.b[i].env)
			kick[i] = kick[i] || h.b[i].kick > 1
		}
	}
	h.L, h.R = h.b[0].level(top[0], kick[0], h.cfg), h.b[1].level(top[1], kick[1], h.cfg)
}

// probe — звук для пробы: слабое касание, щелчки, гул, нарастание. Возвращает порцию по 10 мс и конец.
func probe(kind, n int) ([]byte, bool) {
	const step = hapRate / 100
	out := make([]byte, 0, step*8)
	ms := [...]int{1500, 1600, 1500, 3000}[kind&3]
	for i := range step {
		k := n*step + i
		t := float64(k) / hapRate
		var l, r float64
		switch kind & 3 {
		case 0:
			l = 0.06 * math.Sin(2*math.Pi*160*t)
			r = l
		case 1: // щелчки по 20 мс, по очереди слева и справа
			if ph := math.Mod(t, 0.2); ph < 0.02 {
				v := 0.5 * math.Sin(2*math.Pi*170*ph)
				if int(t/0.2)%2 == 0 {
					l = v
				} else {
					r = v
				}
			}
		case 2:
			l = 0.7 * math.Sin(2*math.Pi*45*t)
			r = l
		case 3:
			l = t / 3 * math.Sin(2*math.Pi*120*t)
			r = l
		}
		out = append(out, 0, 0, 0, 0)
		for _, v := range []float64{l, r} {
			s := uint16(int16(v * 32767))
			out = append(out, byte(s), byte(s>>8))
		}
	}
	return out, n*10 >= ms
}
