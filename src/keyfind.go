package main

// У кнопки с кружком нет места в профиле, и её бит в отчёте у разных Apex 4 может отличаться,
// поэтому программа узнаёт его по нажатию. Номер такой кнопки: байт отчёта и бит, 0x801 — байт 8, бит 1.

// spare — биты кнопок, которые не заняты обычными кнопками, M1–M4 и Home.
var spare = map[int]byte{7: 0xc3, 8: 0xf7}

func spareKey(code int) bool {
	m := code & 255
	return code>>8 < 32 && m != 0 && m&(m-1) == 0 && int(spare[code>>8])&m == m
}

func keyDown(b []byte, code int) bool { return len(b) > code>>8 && b[code>>8]&byte(code) != 0 }

type keyFinder struct {
	base [2]byte
	seen bool
	code int
	done bool // нажали и отпустили
}

// look смотрит на очередной отчёт и говорит, найдена ли кнопка.
func (f *keyFinder) look(b []byte) bool {
	if f.done || len(b) < 31 {
		return f.done
	}
	if !f.seen {
		f.base, f.seen = [2]byte{b[7], b[8]}, true
	}
	if f.code != 0 {
		f.done = !keyDown(b, f.code)
		return f.done
	}
	for i := range 2 {
		for m := 1; m < 256; m <<= 1 {
			if c := (7+i)<<8 | m; spareKey(c) && keyDown(b, c) && f.base[i]&byte(m) == 0 {
				f.code = c
				return false
			}
		}
	}
	return false
}
