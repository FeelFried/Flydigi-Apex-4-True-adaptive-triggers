package main

// Клавиатура и мышь: кнопки, стики и гироскоп геймпада управляют компьютером, пока программа работает.
// В память геймпада эти назначения не пишутся.

const (
	actKey   = 1 // код клавиши Windows
	actMouse = 2 // 1 левая, 2 правая, 3 средняя, 4 назад, 5 вперёд, 6 колесо вверх, 7 колесо вниз
	keyCount = 20
)

// SoftAct назначен одной кнопке. Клавиши с 0x10000 — модификаторы: 1 Ctrl, 2 Shift, 4 Alt, 8 Win.
type SoftAct struct {
	Kind int `json:"kind"`
	Code int `json:"code"`
	Mods int `json:"mods"`
}

type Soft struct {
	On     bool              `json:"on"`
	Keys   [keyCount]SoftAct `json:"keys"` // порядок как в softBits
	Left   int               `json:"left"` // 0 обычный стик, 1 WASD, 2 стрелки, 3 мышь
	Right  int               `json:"right"`
	Sens   int               `json:"sens"`
	Motion int               `json:"motion"` // 0 выключено, 1 мышь всегда, 2 пока держу кнопку, 3 переключать кнопкой
	Hold   int               `json:"hold"`   // номер кнопки для гироскопа
	Gyro   int               `json:"gyro"`
	FlipX  bool              `json:"flipX"`
	FlipY  bool              `json:"flipY"`
}

func (s *Soft) fix() {
	for i := range s.Keys {
		k := &s.Keys[i]
		clamp(&k.Mods, 0, 15)
		if k.Kind == actKey && (k.Code < 0 || k.Code > 254 || k.Code == 0 && k.Mods == 0) || k.Kind == actMouse && (k.Code < 1 || k.Code > 7) || k.Kind < 0 || k.Kind > 2 {
			*k = SoftAct{}
		}
	}
	clamp(&s.Left, 0, 3)
	clamp(&s.Right, 0, 3)
	clamp(&s.Sens, 1, 100)
	clamp(&s.Motion, 0, 3)
	clamp(&s.Hold, 0, keyCount-1)
	clamp(&s.Gyro, 1, 100)
}

// softBits: байт и бит отчёта для кнопок вверх, вправо, вниз, влево, A, B, Select, X, Y, Start, LB, RB, LT, RT, L3, R3, M1–M4.
// Номера совпадают с номерами кнопок в профиле геймпада, M1–M4 идут следом.
var softBits = [keyCount][2]byte{{9, 1}, {9, 2}, {9, 4}, {9, 8}, {9, 0x10}, {9, 0x20}, {9, 0x40}, {9, 0x80}, {10, 1}, {10, 2}, {10, 4}, {10, 8},
	{23, 0}, {24, 0}, {10, 0x40}, {10, 0x80}, {7, 4}, {7, 8}, {7, 0x10}, {7, 0x20}}

func keys(b []byte) (m uint32) {
	for i, k := range softBits {
		if k[1] == 0 && b[k[0]] > 60 || k[1] != 0 && b[k[0]]&k[1] != 0 {
			m |= 1 << i
		}
	}
	return
}

// Event — одно действие ввода Windows.
type Event struct {
	Kind, Code int
	Down       bool
	DX, DY     int
}

type softState struct {
	was    uint32
	active [keyCount]SoftAct // что нажато на самом деле: назначение могли сменить на ходу
	dirs   [2][4]bool
	codes  [2][4]int
	fx, fy float64
	aim    bool
}

func press(a SoftAct, down bool) (out []Event) {
	mods := []Event{}
	for i, vk := range []int{0xA2, 0xA0, 0xA4, 0x5B} {
		if a.Mods&(1<<i) != 0 {
			mods = append(mods, Event{Kind: actKey, Code: vk, Down: down})
		}
	}
	if a.Kind == actMouse {
		if a.Code >= 6 && !down {
			return nil
		}
		return []Event{{Kind: actMouse, Code: a.Code, Down: down}}
	}
	if down {
		out = mods
	}
	if a.Code != 0 {
		out = append(out, Event{Kind: actKey, Code: a.Code, Down: down})
	}
	if !down {
		out = append(out, mods...)
	}
	return
}

// curve: мёртвая зона и плавный разгон курсора.
func curve(v byte) float64 {
	x := (float64(v) - 127.5) / 127.5
	s := 1.0
	if x < 0 {
		x, s = -x, -1
	}
	if x < 0.12 {
		return 0
	}
	x = (x - 0.12) / 0.88
	return s * x * x
}

// step превращает отчёт геймпада в события и возвращает отчёт, из которого занятые кнопки и стики убраны.
// dt — секунд с прошлого отчёта.
func (s *softState) step(c *Soft, b []byte, dt float64) (out []Event, rest []byte) {
	if !c.On || len(b) < 31 {
		return s.release(), b
	}
	rest = append([]byte{}, b...)
	now := keys(b)
	for i := range c.Keys {
		bit := uint32(1) << i
		if now&bit != 0 && s.was&bit == 0 && c.Keys[i].Kind != 0 {
			s.active[i] = c.Keys[i]
			out = append(out, press(s.active[i], true)...)
		}
		if now&bit == 0 && s.active[i].Kind != 0 {
			out = append(out, press(s.active[i], false)...)
			s.active[i] = SoftAct{}
		}
		if c.Keys[i].Kind != 0 || s.active[i].Kind != 0 {
			if k := softBits[i]; k[1] == 0 {
				rest[k[0]] = 0
			} else {
				rest[k[0]] &^= k[1]
			}
		}
	}
	hold := uint32(1) << c.Hold
	switch c.Motion {
	case 0:
		s.aim = false
	case 1:
		s.aim = true
	case 2:
		s.aim = now&hold != 0
	case 3:
		if now&hold != 0 && s.was&hold == 0 {
			s.aim = !s.aim
		}
	}
	s.was = now
	if dt > 0.05 {
		dt = 0.05
	}
	var mx, my float64
	for i, mode := range [2]int{c.Left, c.Right} {
		xi, yi := 17, 19
		if i == 1 {
			xi, yi = 21, 22
		}
		x, y := b[xi], b[yi]
		if mode == 3 {
			k := 18 * float64(c.Sens)
			mx, my = mx+curve(x)*k*dt, my+curve(y)*k*dt
		}
		out = append(out, s.move(i, mode, x, y)...)
		if mode != 0 {
			rest[xi], rest[yi] = 0x7f, 0x7f
		}
	}
	if s.aim {
		// Градусы в секунду: масштаб датчиков Apex 4 из открытого драйвера SDL.
		le := func(i, j int) float64 { return float64(int16(uint16(b[i])|uint16(b[j])<<8)) * 12750 / 32767 }
		yaw, pitch := le(18, 20), le(26, 27)
		if yaw*yaw+pitch*pitch > 9 {
			k := float64(c.Gyro) * 0.4
			if c.FlipX {
				yaw = -yaw
			}
			if c.FlipY {
				pitch = -pitch
			}
			mx, my = mx-yaw*k*dt, my-pitch*k*dt
		}
	}
	s.fx, s.fy = s.fx+mx, s.fy+my
	if dx, dy := int(s.fx), int(s.fy); dx != 0 || dy != 0 {
		s.fx, s.fy = s.fx-float64(dx), s.fy-float64(dy)
		out = append(out, Event{Kind: 3, DX: dx, DY: dy})
	}
	return
}

var dirKeys = [3][4]int{{}, {'W', 'D', 'S', 'A'}, {0x26, 0x27, 0x28, 0x25}}

func (s *softState) move(i, mode int, x, y byte) (out []Event) {
	var want [4]bool
	if mode == 1 || mode == 2 {
		want = [4]bool{y < 80, x > 175, y > 175, x < 80}
	}
	for d, w := range want {
		if s.dirs[i][d] && (!w || dirKeys[mode%3][d] != s.codes[i][d]) {
			out = append(out, Event{Kind: actKey, Code: s.codes[i][d]})
			s.dirs[i][d] = false
		}
		if w && !s.dirs[i][d] {
			s.codes[i][d], s.dirs[i][d] = dirKeys[mode][d], true
			out = append(out, Event{Kind: actKey, Code: s.codes[i][d], Down: true})
		}
	}
	return
}

// release отпускает всё, что нажато: геймпад отключился или назначения выключены.
func (s *softState) release() (out []Event) {
	for i := range s.active {
		if s.active[i].Kind != 0 {
			out = append(out, press(s.active[i], false)...)
		}
	}
	for i := range s.dirs {
		out = append(out, s.move(i, 0, 0x7f, 0x7f)...)
	}
	*s = softState{}
	return
}
