package main

import (
	"encoding/binary"
	"errors"
	"strconv"
	"time"

	"golang.org/x/sys/windows"
)

// Подключение своего USB-устройства через драйвер usbip-win2. Вид команд у версий разный,
// драйвер сверяет размер и чужой отклоняет, ничего не делая.

var vhciGUID = windows.GUID{Data1: 0xB4030C06, Data2: 0xDC5F, Data3: 0x4FCC, Data4: [8]byte{0x87, 0xEB, 0xE5, 0x51, 0x5A, 0x09, 0x35, 0xC0}}

const (
	vhciPlugOnce = 0x0022E018
	vhciPlugout  = 0x0022E004
)

type usbPad struct {
	*usbDS
	num uint32 // порт виртуального концентратора
}

func haveVHCI() bool {
	p, err := devPaths(vhciGUID)
	return err == nil && len(p) > 0
}

func vhci(code uint32, in []byte) error {
	p, err := devPaths(vhciGUID)
	if err != nil {
		return err
	}
	if len(p) == 0 {
		return errNoUSB
	}
	h, err := windows.CreateFile(u16(p[0]), windows.GENERIC_READ|windows.GENERIC_WRITE, windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE, nil, windows.OPEN_EXISTING, 0, 0)
	if err != nil {
		return err
	}
	defer windows.CloseHandle(h)
	var n uint32
	return windows.DeviceIoControl(h, code, &in[0], uint32(len(in)), &in[0], uint32(len(in)), &n, nil)
}

// plugUSB создаёт полный DualSense вместе со звуковой картой.
func plugUSB(out, pcm func([]byte), open func(bool)) (*usbPad, error) {
	if !haveVHCI() {
		return nil, errNoUSB
	}
	d, err := newUSB(out, pcm, open)
	if err != nil {
		return nil, err
	}
	u := &usbPad{usbDS: d}
	back := keepSound()
	for _, l := range [][2]int{{1124, 12}, {1120, 8}, {1100, 8}} { // 0.9.8.1, 0.9.8.0, 0.9.7
		b := make([]byte, l[0])
		binary.LittleEndian.PutUint32(b, uint32(l[0]))
		copy(b[l[1]:], "1-1")
		copy(b[l[1]+32:], strconv.Itoa(d.port()))
		copy(b[l[1]+64:], "127.0.0.1")
		if err = vhci(vhciPlugOnce, b); err == nil {
			if u.num = binary.LittleEndian.Uint32(b[4:]); int32(u.num) > 0 {
				go back()
				return u, nil
			}
			err = errors.New("usbip-win2 не дал порт")
		}
		logf("usbip %d: %v", l[0], err)
	}
	d.stop()
	return nil, err
}

func (u *usbPad) kind() int { return 2 }

func (u *usbPad) send(_ Report, d []byte, pd [4]uint16, touch int) {
	if len(d) >= 31 {
		u.push(dsFrame(0, d, pd, touch)[8:])
	}
}

func (u *usbPad) close() {
	b := make([]byte, 8)
	binary.LittleEndian.PutUint32(b, 8)
	binary.LittleEndian.PutUint32(b[4:], u.num)
	if err := vhci(vhciPlugout, b); err != nil {
		logf("usbip, отключение: %v", err)
	}
	time.Sleep(50 * time.Millisecond)
	u.stop()
}
