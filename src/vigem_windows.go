package main

import (
	"encoding/binary"
	"errors"

	"golang.org/x/sys/windows"
)

// Виртуальный Xbox 360 через драйвер ViGEmBus, протокол из открытого ViGEmClient (MIT).

var vigemGUID = windows.GUID{Data1: 0x96E42B22, Data2: 0xF5E9, Data3: 0x42F8, Data4: [8]byte{0xB0, 0x43, 0xED, 0x0F, 0x93, 0x2F, 0x01, 0x4F}}

const (
	ioPlug   = 0x2A<<16 | 2<<14 | 0x801<<2
	ioUnplug = 0x2A<<16 | 2<<14 | 0x802<<2
	ioCheck  = 0x2A<<16 | 2<<14 | 0x803<<2
	ioReady  = 0x2A<<16 | 2<<14 | 0x804<<2
	ioNotify = 0x2A<<16 | 3<<14 | 0xA01<<2
	ioSubmit = 0x2A<<16 | 2<<14 | 0xA02<<2
)

var errNoBus = errors.New("Не найден драйвер ViGEmBus. Установите его и перезапустите программу.")

type vigem struct {
	h      windows.Handle
	stop   windows.Handle
	serial uint32
	ds     bool
	done   chan struct{}
}

func (v *vigem) ctl(code uint32, in, out []byte) error {
	ev, err := windows.CreateEvent(nil, 1, 0, nil)
	if err != nil {
		return err
	}
	defer windows.CloseHandle(ev)
	ov := &windows.Overlapped{HEvent: ev}
	var n uint32
	var op *byte
	if len(out) > 0 {
		op = &out[0]
	}
	err = windows.DeviceIoControl(v.h, code, &in[0], uint32(len(in)), op, uint32(len(out)), &n, ov)
	if err == windows.ERROR_IO_PENDING {
		if r, _ := windows.WaitForMultipleObjects([]windows.Handle{ev, v.stop}, false, windows.INFINITE); r != windows.WAIT_OBJECT_0 {
			windows.CancelIoEx(v.h, ov)
		}
		err = windows.GetOverlappedResult(v.h, ov, &n, true)
	}
	return err
}

// plugIn создаёт виртуальный геймпад; on получает вибрацию, которую просит игра.
func plugIn(on func(l, r byte)) (*vigem, error) {
	return plug(vigemGUID, errNoBus, words(0, 0x028E<<16|0x045E), false, func(v *vigem) {
		b := words(12, v.serial, 0)
		if v.ctl(ioNotify, b, b) != nil {
			v.rest()
			return
		}
		on(b[8], b[9])
	})
}

// Виртуальный DualSense: драйвер Flydigi вырос из ViGEmBus и понимает те же команды.
var dsGUID = windows.GUID{Data1: 0x160D291B, Data2: 0x22C3, Data3: 0x4EB7, Data4: [8]byte{0xA6, 0xA2, 0x8F, 0x8F, 0x78, 0xAE, 0x4A, 0xD2}}

const (
	ioSubmitDS = 0x2A<<16 | 2<<14 | 0xA03<<2
	ioNotifyDS = 0x2A<<16 | 2<<14 | 0xA04<<2
)

var errNoDS = errors.New("Не найден драйвер виртуального DualSense")

// plugDS создаёт виртуальный DualSense; on получает выходные отчёты игры.
func plugDS(on func([]byte)) (*vigem, error) {
	return plug(dsGUID, errNoDS, words(2, 0x0CE6<<16|0x054C), true, func(v *vigem) { v.ring(on) })
}

// ring держит у драйвера сразу несколько ожидающих запросов. Эффект курка игра часто шлёт один раз,
// а драйвер выбрасывает отчёт, если его в этот миг никто не ждёт.
func (v *vigem) ring(on func([]byte)) {
	type slot struct {
		ov  windows.Overlapped
		buf [0x38]byte
		err error
	}
	var s [8]*slot
	ask := func(x *slot) {
		copy(x.buf[:], words(0x38, v.serial))
		windows.ResetEvent(x.ov.HEvent)
		var n uint32
		x.err = windows.DeviceIoControl(v.h, ioNotifyDS, &x.buf[0], 0x38, &x.buf[0], 0x38, &n, &x.ov)
	}
	for i := range s {
		ev, err := windows.CreateEvent(nil, 1, 0, nil)
		if err != nil {
			v.rest()
			break
		}
		s[i] = &slot{ov: windows.Overlapped{HEvent: ev}}
		ask(s[i])
	}
	stopped := s[len(s)-1] == nil
	for i := 0; !stopped; i = (i + 1) % len(s) {
		x := s[i]
		var n uint32
		if x.err == windows.ERROR_IO_PENDING {
			if r, _ := windows.WaitForMultipleObjects([]windows.Handle{v.stop, x.ov.HEvent}, false, windows.INFINITE); r != windows.WAIT_OBJECT_0+1 {
				break
			}
			x.err = windows.GetOverlappedResult(v.h, &x.ov, &n, true)
		}
		if x.err == nil {
			on(x.buf[8:])
		} else {
			v.rest()
			if r, _ := windows.WaitForSingleObject(v.stop, 0); r == windows.WAIT_OBJECT_0 {
				break
			}
		}
		ask(x)
	}
	for _, x := range s {
		if x == nil {
			continue
		}
		if x.err == windows.ERROR_IO_PENDING {
			var n uint32
			windows.CancelIoEx(v.h, &x.ov)
			windows.GetOverlappedResult(v.h, &x.ov, &n, true)
		}
		windows.CloseHandle(x.ov.HEvent)
	}
}

// rest — пауза после ошибки, чтобы не крутить цикл впустую.
func (v *vigem) rest() { windows.WaitForSingleObject(v.stop, 100) }

func plug(guid windows.GUID, missing error, kind []byte, ds bool, listen func(*vigem)) (*vigem, error) {
	paths, err := devPaths(guid)
	if err != nil {
		return nil, err
	}
	v := &vigem{ds: ds, done: make(chan struct{})}
	if v.stop, err = windows.CreateEvent(nil, 1, 0, nil); err != nil {
		return nil, err
	}
	for _, p := range paths {
		w, _ := windows.UTF16PtrFromString(p)
		h, err := windows.CreateFile(w, windows.GENERIC_READ|windows.GENERIC_WRITE, windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE, nil, windows.OPEN_EXISTING, windows.FILE_ATTRIBUTE_NORMAL|windows.FILE_FLAG_OVERLAPPED, 0)
		if err != nil {
			continue
		}
		v.h = h
		if v.ctl(ioCheck, words(8, 1), nil) == nil {
			break
		}
		windows.CloseHandle(h)
		v.h = 0
	}
	if v.h == 0 {
		windows.CloseHandle(v.stop)
		return nil, missing
	}
	for s := uint32(1); s <= 16; s++ {
		// Размер 16, номер, тип, VID и PID.
		if v.ctl(ioPlug, append(words(16, s), kind...), nil) == nil {
			v.serial = s
			break
		}
	}
	if v.serial == 0 {
		windows.CloseHandle(v.h)
		windows.CloseHandle(v.stop)
		return nil, errors.New("Драйвер не дал создать виртуальный геймпад")
	}
	if !ds {
		v.ctl(ioReady, words(8, v.serial), nil) // старые версии этой команды не знают, это не ошибка
	}
	go func() {
		defer close(v.done)
		for {
			if r, _ := windows.WaitForSingleObject(v.stop, 0); r == windows.WAIT_OBJECT_0 {
				return
			}
			listen(v)
		}
	}()
	return v, nil
}

func (v *vigem) submit(r Report) error {
	b := words(20, v.serial)
	b = binary.LittleEndian.AppendUint16(b, r.Buttons)
	b = append(b, r.LT, r.RT)
	for _, a := range []int16{r.LX, r.LY, r.RX, r.RY} {
		b = binary.LittleEndian.AppendUint16(b, uint16(a))
	}
	return v.ctl(ioSubmit, b, nil)
}

// vpad — виртуальный геймпад, который видит игра: 0 Xbox, 1 DualSense без звука, 2 полный DualSense.
type vpad interface {
	send(r Report, d []byte, pd [4]uint16, touch int)
	kind() int
	close()
}

func (v *vigem) kind() int {
	if v.ds {
		return 1
	}
	return 0
}

func (v *vigem) send(r Report, d []byte, pd [4]uint16, touch int) {
	if !v.ds {
		v.submit(r)
	} else if len(d) >= 31 {
		v.ctl(ioSubmitDS, dsFrame(v.serial, d, pd, touch), nil)
	}
}

func (v *vigem) close() {
	var n uint32
	in := words(8, v.serial)
	ev, _ := windows.CreateEvent(nil, 1, 0, nil)
	ov := &windows.Overlapped{HEvent: ev}
	if windows.DeviceIoControl(v.h, ioUnplug, &in[0], 8, nil, 0, &n, ov) == windows.ERROR_IO_PENDING {
		windows.GetOverlappedResult(v.h, ov, &n, true)
	}
	windows.CloseHandle(ev)
	windows.SetEvent(v.stop)
	<-v.done
	windows.CloseHandle(v.h)
	windows.CloseHandle(v.stop)
}
