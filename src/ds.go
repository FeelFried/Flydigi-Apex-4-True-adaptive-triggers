package main

import "encoding/binary"

// Режим DualSense: игра сама задаёт эффекты курков, программа переводит их в режимы Apex 4.

// dsOut — то, что просит игра: левый и правый мотор, эффекты курков (режим и десять параметров).
type dsOut struct {
	L, R   byte
	Motors bool
	Trig   [2]*[11]byte // 0 левый, 1 правый; nil — игра этот курок не трогает
	Light  *[3]byte     // цвет полосы; nil — игра его не трогает
}

// parseDS разбирает выходной отчёт DualSense (номер 2, дальше 47 байт).
func parseDS(b []byte) (o dsOut, ok bool) {
	if len(b) < 48 || b[0] != 2 {
		return o, false
	}
	// Моторы: старый флаг совместимости, выбор «вибрация вместо звука» или новый флаг из третьего байта.
	// Space Station признаёт только два точных значения первого байта, поэтому в ней моторы часто молчат.
	if b[1]&3 != 0 || b[39]&4 != 0 {
		o.Motors, o.R, o.L = true, b[3], b[4]
	}
	if b[1]&4 != 0 {
		o.Trig[1] = (*[11]byte)(append([]byte{}, b[11:22]...))
	}
	if b[1]&8 != 0 {
		o.Trig[0] = (*[11]byte)(append([]byte{}, b[22:33]...))
	}
	if b[2]&4 != 0 {
		o.Light = &[3]byte{b[45], b[46], b[47]}
	}
	return o, true
}

// dsTrig помнит эффект курка и зону хода, в которой курок находится.
type dsTrig struct {
	fx   [11]byte
	zone int
}

// power — сила эффекта для показа в окне.
func (e Effect) power() int {
	switch e.Mode {
	case 1:
		return e.P[1]
	case 2, 3:
		return e.P[2]
	}
	return 0
}

func zoneStart(z int) int { return min(z*256/10, 192) }

// force переводит силу 0–7 в 0–255.
func force(v int) int { return (v + 1) * 32 * 255 / 256 }

// zones: у эффектов по зонам сила своя на каждой десятой части хода.
func (d *dsTrig) zones(pos byte) (from, power int, ok bool) {
	mask := int(binary.LittleEndian.Uint16(d.fx[1:]))
	pow := binary.LittleEndian.Uint32(d.fx[3:])
	// Граница зоны с запасом, чтобы дрожащий на ней курок не получал команды без конца.
	if z := int(pos) * 10 / 256; z != d.zone {
		if lo, hi := d.zone*256/10-5, (d.zone+1)*256/10+5; int(pos) < lo || int(pos) >= hi || z > d.zone+1 || z < d.zone-1 {
			d.zone = z
		}
	}
	first := -1
	for z := 0; z < 10; z++ {
		if mask>>z&1 == 0 {
			continue
		}
		if first < 0 || z-1 >= 0 && mask>>(z-1)&1 == 0 {
			first = z // начало сплошного участка
		}
		if z >= d.zone {
			return zoneStart(first), force(int(pow >> (3 * z) & 7)), true
		}
	}
	return 0, 0, false
}

func part(v, pct int) int {
	if v <= 0 || pct <= 0 {
		return 0
	}
	return min(max(v*pct/100, 1), 255)
}

func ends(mask int) (a, b int) {
	a, b = -1, -1
	for z := 0; z < 10; z++ {
		if mask>>z&1 != 0 {
			if a < 0 {
				a = z
			}
			b = z
		}
	}
	return
}

// at — режим Apex 4 для текущего положения курка.
func (d *dsTrig) at(pos byte, c *Config) Effect {
	p := func(i int) int { return int(d.fx[1+i]) }
	hold := func(from, v int) Effect {
		if v = part(v, c.DSForce); v == 0 {
			return Effect{}
		}
		return Effect{1, [5]int{min(from, 192), v}}
	}
	shot := func(from, to, v int) Effect {
		if v = part(v, c.DSForce); v == 0 || to <= from {
			return Effect{}
		}
		return Effect{3, [5]int{min(from, 192), min(max(to-from, 10), 255), v}}
	}
	shake := func(from, v, hz int) Effect {
		if v = part(v, c.DSShake); v == 0 || hz == 0 {
			return Effect{}
		}
		return Effect{2, [5]int{min(from, 192), 1, v, min(hz, 255)}}
	}
	a, b := ends(int(binary.LittleEndian.Uint16(d.fx[1:])))
	switch d.fx[0] {
	case 0x01:
		return hold(p(0), p(1))
	case 0x02:
		return shot(p(0), p(1), p(2))
	case 0x06:
		return shake(p(2), p(1), p(0))
	case 0x11:
		return hold(p(0), min(p(1), 10)*255/10)
	case 0x12:
		return shot(p(0), p(1), min(p(2), 10)*255/10)
	case 0x21:
		if from, v, ok := d.zones(pos); ok {
			return hold(from, v)
		}
	case 0x26:
		if from, v, ok := d.zones(pos); ok {
			return shake(from, v, p(8))
		}
	case 0x25: // спусковой крючок
		if a >= 0 {
			return shot(zoneStart(a), b*256/10, force(p(2)&7))
		}
	case 0x22: // тетива: натяжение и срыв
		if a >= 0 {
			return shot(zoneStart(a), b*256/10, force(p(2)&7))
		}
	case 0x23: // галоп
		if a >= 0 {
			return shake(zoneStart(a), 160, p(3))
		}
	case 0x27: // пулемёт
		if a >= 0 {
			return shake(zoneStart(a), force(max(p(2)&7, p(2)>>3&7)), p(3))
		}
	}
	return Effect{}
}

// dsFrame — входной отчёт для виртуального DualSense: размер и номер впереди, как ждёт драйвер.
func dsFrame(serial uint32, b []byte, paddles [4]uint16, touch int) []byte {
	out := words(0x20, serial)
	bit := func(i int, m byte) bool { return b[i]&m != 0 }
	on := func(v bool, m byte) byte {
		if v {
			return m
		}
		return 0
	}
	r, _ := parse(b, paddles)
	has := func(m uint16) bool { return r.Buttons&m != 0 }
	up, down, left, right := has(1), has(2), has(4), has(8)
	hat := byte(8)
	switch {
	case up && right:
		hat = 1
	case down && right:
		hat = 3
	case down && left:
		hat = 5
	case up && left:
		hat = 7
	case up:
		hat = 0
	case right:
		hat = 2
	case down:
		hat = 4
	case left:
		hat = 6
	}
	create, pad := has(0x20), false
	switch {
	case touch >= 1 && touch <= 4:
		pad = bit(7, 2<<touch)
	case touch > 255:
		pad = keyDown(b, touch)
	case touch == 5:
		create, pad = false, create
	}
	out = append(out, b[17], b[19], b[21], b[22], r.LT, r.RT,
		hat|on(has(0x4000), 0x10)|on(has(0x1000), 0x20)|on(has(0x2000), 0x40)|on(has(0x8000), 0x80),
		on(has(0x100), 1)|on(has(0x200), 2)|on(r.LT > 0, 4)|on(r.RT > 0, 8)|on(create, 0x10)|on(has(0x10), 0x20)|on(has(0x40), 0x40)|on(has(0x80), 0x80),
		on(has(0x400), 1)|on(pad, 2))
	// Масштаб DualSense — из калибровки виртуального геймпада.
	g, a := motion(b)
	for _, v := range []float64{g[0] * 16.38, g[1] * 16.38, g[2] * 16.38, a[0] * 8200, a[1] * 8200, a[2] * 8200} {
		out = binary.LittleEndian.AppendUint16(out, uint16(int16(min(max(v, -32768), 32767))))
	}
	return append(out, make([]byte, 0x20-len(out))...)
}

func words(v ...uint32) []byte {
	b := make([]byte, 0, 4*len(v))
	for _, x := range v {
		b = binary.LittleEndian.AppendUint32(b, x)
	}
	return b
}

// motion читает датчики: градусы в секунду и g. Масштаб Apex 4 взят из открытого драйвера SDL.
func motion(b []byte) (g, a [3]float64) {
	le := func(i, j int) float64 { return float64(int16(uint16(b[i]) | uint16(b[j])<<8)) }
	if len(b) >= 31 {
		const k = 12750.0 / 32767
		if x, y, z := le(11, 12), le(13, 14), le(15, 16); x*x+y*y+z*z > 3000*3000 {
			// Сырой режим для DualSense: датчики уже в его единицах и порядке.
			return [3]float64{le(26, 27) / 16.38, le(29, 30) / 16.38, le(18, 20) / 16.38}, [3]float64{x / 8200, y / 8200, z / 8200}
		}
		g = [3]float64{le(26, 27) * k, le(18, 20) * k, -le(29, 30) * 3500 / 32767}
		a = [3]float64{-le(11, 12) / 800, le(15, 16) / 800, le(13, 14) / 800}
	}
	return
}
