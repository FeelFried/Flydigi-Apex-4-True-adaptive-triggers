package main

import (
	"bytes"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"io"
	"net"
	"sync"
	"time"
	"unicode/utf16"
)

// Полный DualSense по кабелю: геймпад вместе со звуковой картой, куда игры шлют вибрацию.
// Windows подключает его через драйвер usbip-win2, а мы отвечаем как само устройство.
// Устройство USB и протокол повторяют ds5-bt-haptics (MIT, yyusvf) и DS5Dongle (MIT, awalol).

func unhex(s string) []byte {
	b, err := hex.DecodeString(string(bytes.Join(bytes.Fields([]byte(s)), nil)))
	if err != nil {
		panic(err)
	}
	return b
}

var (
	dsDevice = unhex("12010002 00000040 4c05e60c 00010102 0001")
	dsConfig = unhex(`0902e300040100c0fa0904000000010100000a2401000149000201020c240201
01010604330000000c24060201010300000000000924030301030402000c2402
0402040302030000000924060504010300000924030601010105000904010000
01020000090401010101020000072401010101000b2402010402100180bb0009
0501098801010000072501000000000904020000010200000904020101010200
00072401060101000b2402010202100180bb0009058205c40001000007250100
0000000904030002030000000921110100012251010705840340000107050303
400001`)
	dsHID = unhex(`05010905a1018501093009310932093509330934150026ff0075089506810206
00ff09209501810205010939150025073500463b016514750495018142650005
091901290f150025017501950f81020600ff0921950d81020600ff0922150026
ff0075089534810285020923952f9102850509339528b10285080934952fb102
850909249513b102850a0925951ab102850b09419529b102850c09429529b102
85200926953fb102852109279504b10285220940953fb10285800928953fb102
85810929953fb1028582092a9509b1028583092b953fb1028584092c953fb102
8585092d9502b10285a0092e9501b10285e0092f953fb10285f00930953fb102
85f10931953fb10285f20932950fb10285f40935953fb10285f509369503b102
85f60937953fb10285f70938953fb10285f80939953fb10285f9093a953fb102
85fa093b953fb10285fb093c953fb102c0`)
	// Ответы на служебные запросы: калибровка датчиков, адрес, прошивка. Прошивка 06.30 — последняя
	// для этого вида плат; со старой Steam предлагает обновление, которое ставить некуда.
	dsFeature = map[byte][]byte{
		0x05: unhex("05090001 00f9ff98 227fdd97 2273dd85 226add1c 021c0218 200be0aa 1f72dfe6 1fdadf0b 00000000 00"),
		0x09: unhex("09342945 46c70208 2500061a 19c1981c 00000000"),
		0x20: unhex(`204a756c 20203420 32303235 31303a31 303a3330 02000400 13050000 08000701 50580000 00000000 00000000 30060000 38000100 0b000100 06000000 00000000`),
	}
)

func dsString(i byte) []byte {
	switch i {
	case 0:
		return []byte{4, 3, 9, 4}
	case 1, 2:
		out := []byte{0, 3}
		for _, c := range utf16.Encode([]rune([]string{"Sony Interactive Entertainment", "DualSense Wireless Controller"}[i-1])) {
			out = append(out, byte(c), byte(c>>8))
		}
		out[0] = byte(len(out))
		return out
	}
	return nil
}

// urb — один запрос Windows к устройству.
type urb struct {
	seq     uint32
	in      bool
	ep      int
	length  int
	start   uint32
	setup   [8]byte
	data    []byte
	packets [][2]uint32 // место и длина пакетов звука
	due     time.Duration
}

// usbDS — виртуальный DualSense. out получает отчёты игры, pcm — звук, open — открыт ли звуковой канал.
type usbDS struct {
	out  func([]byte)
	pcm  func([]byte)
	open func(bool)

	ln     net.Listener
	mu     sync.Mutex
	conn   net.Conn
	wait   []*urb // Windows ждёт отчёт геймпада
	last   []byte
	fresh  bool
	iso    [2][]*urb // звук: наружу и микрофон
	next   [2]time.Duration
	kick   chan struct{}
	alt    [4]byte
	mute   [2]byte
	volume [2]int16
	seq    byte
	stamp  uint32 // время последнего отчёта в третях микросекунды
	quit   chan struct{}
	once   sync.Once
}

func newUSB(out, pcm func([]byte), open func(bool)) (*usbDS, error) {
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		return nil, err
	}
	d := &usbDS{out: out, pcm: pcm, open: open, ln: ln, kick: make(chan struct{}, 1), quit: make(chan struct{}), volume: [2]int16{0, 48 * 256}}
	go d.accept()
	go d.pace()
	return d, nil
}

func (d *usbDS) port() int { return d.ln.Addr().(*net.TCPAddr).Port }

func (d *usbDS) stop() {
	d.once.Do(func() {
		close(d.quit)
		d.ln.Close()
		d.mu.Lock()
		if d.conn != nil {
			d.conn.Close()
		}
		d.mu.Unlock()
	})
}

func (d *usbDS) accept() {
	for {
		c, err := d.ln.Accept()
		if err != nil {
			return
		}
		go d.serve(c)
	}
}

func (d *usbDS) about() []byte {
	b := make([]byte, 312)
	copy(b, "/sys/devices/virtual/apex4studio/1-1")
	copy(b[256:], "1-1")
	be := binary.BigEndian
	be.PutUint32(b[288:], 1)
	be.PutUint32(b[292:], 1)
	be.PutUint32(b[296:], 2) // полная скорость
	be.PutUint16(b[300:], 0x054C)
	be.PutUint16(b[302:], 0x0CE6)
	be.PutUint16(b[304:], 0x0100)
	b[309], b[310], b[311] = 1, 1, 4
	return b
}

func (d *usbDS) serve(c net.Conn) {
	defer c.Close()
	if t, ok := c.(*net.TCPConn); ok {
		t.SetNoDelay(true)
	}
	c.SetReadDeadline(time.Now().Add(5 * time.Second))
	h := make([]byte, 8)
	if _, err := io.ReadFull(c, h); err != nil {
		return
	}
	be := binary.BigEndian
	switch be.Uint16(h[2:]) {
	case 0x8005: // список устройств
		c.Write(append(append([]byte{1, 0x11, 0, 5, 0, 0, 0, 0, 0, 0, 0, 1}, d.about()...), 1, 1, 0, 0, 1, 2, 0, 0, 1, 2, 0, 0, 3, 0, 0, 0))
		return
	case 0x8003:
	default:
		return
	}
	id := make([]byte, 32)
	if _, err := io.ReadFull(c, id); err != nil {
		return
	}
	d.mu.Lock()
	busy := d.conn != nil
	if !busy {
		d.conn = c
	}
	d.mu.Unlock()
	if busy || string(bytes.TrimRight(id, "\x00")) != "1-1" {
		c.Write([]byte{1, 0x11, 0, 3, 0, 0, 0, 1})
		return
	}
	c.SetReadDeadline(time.Time{})
	c.Write(append([]byte{1, 0x11, 0, 3, 0, 0, 0, 0}, d.about()...))
	d.loop(c)
	d.mu.Lock()
	d.conn, d.wait, d.iso, d.alt, d.next = nil, nil, [2][]*urb{}, [4]byte{}, [2]time.Duration{}
	d.mu.Unlock()
	d.open(false)
}

func (d *usbDS) loop(c net.Conn) {
	be := binary.BigEndian
	h := make([]byte, 48)
	for {
		if _, err := io.ReadFull(c, h); err != nil {
			return
		}
		seq := be.Uint32(h[4:])
		switch be.Uint32(h) {
		case 1:
			u := &urb{seq: seq, in: be.Uint32(h[12:]) == 1, ep: int(be.Uint32(h[16:]) & 15), length: int(int32(be.Uint32(h[24:]))), start: be.Uint32(h[28:])}
			copy(u.setup[:], h[40:])
			n := int(int32(be.Uint32(h[32:])))
			if u.length < 0 || u.length > 1<<20 || n > 4096 {
				return
			}
			if !u.in && u.length > 0 {
				u.data = make([]byte, u.length)
				if _, err := io.ReadFull(c, u.data); err != nil {
					return
				}
			}
			if n > 0 {
				b := make([]byte, n*16)
				if _, err := io.ReadFull(c, b); err != nil {
					return
				}
				for ; len(b) > 0; b = b[16:] {
					u.packets = append(u.packets, [2]uint32{be.Uint32(b), be.Uint32(b[4:])})
				}
			}
			d.submit(u)
		case 2:
			r := make([]byte, 48)
			be.PutUint32(r, 4)
			be.PutUint32(r[4:], seq)
			d.mu.Lock()
			if d.unlink(be.Uint32(h[20:])) {
				be.PutUint32(r[20:], 0xffffff98) // −104: запрос снят
			}
			d.write(r)
			d.mu.Unlock()
		default:
			return
		}
	}
}

func (d *usbDS) write(b []byte) {
	if d.conn != nil {
		d.conn.Write(b)
	}
}

func drop(l *[]*urb, seq uint32) bool {
	for i, u := range *l {
		if u.seq == seq {
			*l = append((*l)[:i:i], (*l)[i+1:]...)
			return true
		}
	}
	return false
}

func (d *usbDS) unlink(seq uint32) bool {
	return drop(&d.wait, seq) || drop(&d.iso[0], seq) || drop(&d.iso[1], seq)
}

// done отвечает на запрос; вызывать под d.mu.
func (d *usbDS) done(u *urb, ok bool, data []byte) {
	be := binary.BigEndian
	r := make([]byte, 48, 48+len(data)+16*len(u.packets))
	be.PutUint32(r, 3)
	be.PutUint32(r[4:], u.seq)
	be.PutUint32(r[28:], u.start)
	if !ok {
		be.PutUint32(r[20:], 0xffffffe0) // −32: отказ
	} else if u.in {
		be.PutUint32(r[24:], uint32(len(data)))
		r = append(r, data...)
	} else {
		be.PutUint32(r[24:], uint32(len(u.data)))
	}
	if len(u.packets) > 0 {
		be.PutUint32(r[32:], uint32(len(u.packets)))
		for _, p := range u.packets {
			n := p[1]
			if u.in {
				n = min(n, 192)
			}
			r = be.AppendUint32(r, p[0])
			r = be.AppendUint32(r, p[1])
			r = be.AppendUint32(r, n)
			r = be.AppendUint32(r, 0)
		}
	}
	d.write(r)
}

func (d *usbDS) submit(u *urb) {
	switch {
	case u.ep == 0:
		d.control(u)
		return
	case len(u.packets) > 0:
		if !u.in && u.ep == 1 {
			d.pcm(u.data)
		}
		k := 0
		if u.in {
			k = 1
		}
		d.mu.Lock()
		// Пакет звука длится миллисекунду: отвечаем в том же темпе, что настоящая шина.
		d.next[k] = max(d.next[k], mono()) + time.Duration(len(u.packets))*time.Millisecond
		u.due = d.next[k]
		d.iso[k] = append(d.iso[k], u)
		d.mu.Unlock()
		select {
		case d.kick <- struct{}{}:
		default:
		}
		return
	case u.in && u.ep == 4:
		d.mu.Lock()
		if d.fresh {
			d.fresh = false
			d.done(u, true, d.last)
		} else {
			d.wait = append(d.wait, u)
		}
		d.mu.Unlock()
		return
	case !u.in && u.ep == 3:
		d.out(u.data)
		d.reply(u, true, nil)
		return
	}
	d.reply(u, false, nil)
}

func (d *usbDS) reply(u *urb, ok bool, data []byte) {
	d.mu.Lock()
	d.done(u, ok, data)
	d.mu.Unlock()
}

// pace отдаёт звуковые запросы по времени.
func (d *usbDS) pace() {
	for {
		d.mu.Lock()
		now := mono()
		var near time.Duration
		for k := range d.iso {
			for len(d.iso[k]) > 0 && d.iso[k][0].due <= now {
				u := d.iso[k][0]
				d.iso[k] = d.iso[k][1:]
				var data []byte
				if u.in { // микрофон молчит
					n := 0
					for _, p := range u.packets {
						n += int(min(p[1], 192))
					}
					data = make([]byte, n)
				}
				d.done(u, true, data)
			}
			if len(d.iso[k]) > 0 && (near == 0 || d.iso[k][0].due < near) {
				near = d.iso[k][0].due
			}
		}
		d.mu.Unlock()
		if near == 0 {
			select {
			case <-d.quit:
				return
			case <-d.kick:
			}
			continue
		}
		time.Sleep(max(min(near-mono(), time.Millisecond), 100*time.Microsecond))
		select {
		case <-d.quit:
			return
		default:
		}
	}
}

func (d *usbDS) control(u *urb) {
	s := u.setup
	val, idx, size := int(s[2])|int(s[3])<<8, int(s[4])|int(s[5])<<8, int(s[6])|int(s[7])<<8
	var r []byte
	ok := true
	switch kind := s[0] >> 5 & 3; {
	case kind == 0:
		switch s[1] {
		case 6:
			switch s[3] {
			case 1:
				r = dsDevice
			case 2:
				r = dsConfig
			case 3:
				r = dsString(s[2])
			case 0x22:
				r = dsHID
			case 0x21:
				r = dsConfig[len(dsConfig)-23 : len(dsConfig)-14]
			}
			ok = r != nil
		case 0:
			r = []byte{0, 0}
		case 8:
			r = []byte{1}
		case 10:
			r = []byte{d.alt[idx&3]}
		case 11:
			d.mu.Lock()
			d.alt[idx&3] = byte(val)
			d.mu.Unlock()
			if idx&255 == 1 {
				d.open(val != 0)
			}
		case 1, 3, 9:
		default:
			ok = false
		}
	case kind == 1 && s[0]&31 == 1 && idx&255 == 3:
		r, ok = d.hid(s[1], s[3], s[2], size, u.data)
	case kind == 1:
		r, ok = d.audio(s, u.data)
	default:
		ok = false
	}
	if u.in {
		r = r[:min(len(r), size)]
	}
	d.reply(u, ok, r)
}

func (d *usbDS) hid(req, kind, id byte, size int, data []byte) ([]byte, bool) {
	switch req {
	case 1:
		if kind == 3 {
			if f := dsFeature[id]; f != nil {
				return f, true
			}
			f := make([]byte, max(min(size, 64), 1))
			f[0] = id
			return f, true
		}
		d.mu.Lock()
		defer d.mu.Unlock()
		return d.last, kind == 1 && d.last != nil
	case 9:
		if kind == 2 && len(data) > 0 {
			if data[0] != 2 {
				data = append([]byte{2}, data...)
			}
			d.out(data)
		}
		return nil, true
	case 10, 11:
		return nil, true
	}
	return nil, false
}

// audio — громкость, отключение звука и частота, которые Windows спрашивает у звуковой карты.
func (d *usbDS) audio(s [8]byte, data []byte) ([]byte, bool) {
	get := s[0]&0x80 != 0
	if s[0]&31 == 2 {
		if get {
			return []byte{0x80, 0xbb, 0}, true
		}
		return nil, true
	}
	k := map[byte]int{2: 0, 5: 1}[s[5]]
	if s[5] != 2 && s[5] != 5 || s[3] != 1 && s[3] != 2 {
		return nil, false
	}
	if !get {
		if s[3] == 1 && len(data) > 0 {
			d.mute[k] = data[0]
		} else if s[3] == 2 && len(data) > 1 {
			d.volume[k] = int16(binary.LittleEndian.Uint16(data))
		}
		return nil, s[1] == 1
	}
	if s[3] == 1 {
		return []byte{d.mute[k]}, true
	}
	v := []int16{d.volume[k], [2]int16{-100 * 256, 0}[k], [2]int16{0, 48 * 256}[k], [2]int16{256, 122}[k]}
	if s[1] < 0x81 || s[1] > 0x84 {
		return nil, false
	}
	return binary.LittleEndian.AppendUint16(nil, uint16(v[s[1]-0x81])), true
}

// push отдаёт Windows новое состояние геймпада; core — 24 байта из dsFrame после размера и номера.
func (d *usbDS) push(core []byte) {
	b := make([]byte, 64)
	b[0] = 1
	copy(b[1:7], core[:6])
	copy(b[8:11], core[6:9])
	copy(b[16:28], core[9:21])
	d.mu.Lock()
	defer d.mu.Unlock()
	d.seq++
	b[7] = d.seq
	// Игры делят поворот на отрезки по этому времени, поэтому оно обязано расти с каждым отчётом.
	t := uint32(uint64(mono().Nanoseconds()) * 3 / 1000)
	if int32(t-d.stamp) <= 0 {
		t = d.stamp + 3
	}
	d.stamp = t
	binary.LittleEndian.PutUint32(b[28:], t)
	b[33], b[37] = 0x80, 0x80 // пальцев на тачпаде нет
	if core[8]&2 != 0 {       // нажатие тачпада: палец посередине
		copy(b[33:], []byte{1, 960 & 255, 960>>8 | 540&15<<4, 540 >> 4})
	}
	b[53], b[54] = 0x29, 0x18 // заряжен, подключён кабелем
	d.last = b
	if len(d.wait) > 0 {
		u := d.wait[0]
		d.wait = d.wait[1:]
		d.done(u, true, b)
		d.fresh = false
	} else {
		d.fresh = true
	}
}

var errNoUSB = errors.New("Не найден драйвер usbip-win2")
