package main

import (
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	pSendInput = user32.NewProc("SendInput")
	pMapKey    = user32.NewProc("MapVirtualKeyW")
	xinput     = windows.NewLazySystemDLL("xinput1_4.dll")
	pXGet      = xinput.NewProc("XInputGetState")
	pXSet      = xinput.NewProc("XInputSetState")
)

// winInput повторяет структуру INPUT для 64-битной Windows: тип, выравнивание и 32 байта данных.
type winInput struct {
	Type uint32
	_    uint32
	Data [32]byte
}

func play(ev []Event) {
	if len(ev) == 0 {
		return
	}
	in := make([]winInput, 0, len(ev))
	for _, e := range ev {
		var x winInput
		switch e.Kind {
		case actKey:
			x.Type = 1
			k := (*struct {
				VK, Scan    uint16
				Flags, Time uint32
				Extra       uintptr
			})(unsafe.Pointer(&x.Data[0]))
			k.VK = uint16(e.Code)
			sc, _, _ := pMapKey.Call(uintptr(e.Code), 4)
			k.Scan = uint16(sc & 0xff)
			if sc>>8 == 0xe0 || sc>>8 == 0xe1 || extended(e.Code) {
				k.Flags |= 1
			}
			if k.Scan != 0 && !mediaKey(e.Code) {
				k.Flags |= 8 // игры читают скан-код
			}
			if !e.Down {
				k.Flags |= 2
			}
		default:
			m := (*struct {
				DX, DY            int32
				Data, Flags, Time uint32
				Extra             uintptr
			})(unsafe.Pointer(&x.Data[0]))
			if e.Kind == 3 {
				m.DX, m.DY, m.Flags = int32(e.DX), int32(e.DY), 1
				break
			}
			up := uint32(0)
			if !e.Down {
				up = 1
			}
			switch e.Code {
			case 1:
				m.Flags = 2 << up
			case 2:
				m.Flags = 8 << up
			case 3:
				m.Flags = 0x20 << up
			case 4, 5:
				m.Flags, m.Data = 0x80<<up, uint32(e.Code-3)
			case 6:
				m.Flags, m.Data = 0x800, 120
			case 7:
				m.Flags, m.Data = 0x800, ^uint32(119)
			}
		}
		in = append(in, x)
	}
	pSendInput.Call(uintptr(len(in)), uintptr(unsafe.Pointer(&in[0])), unsafe.Sizeof(in[0]))
}

func mediaKey(vk int) bool { return vk >= 0xA6 && vk <= 0xB7 }

func extended(vk int) bool {
	switch vk {
	case 0x21, 0x22, 0x23, 0x24, 0x25, 0x26, 0x27, 0x28, 0x2D, 0x2E, 0x5B, 0x5C, 0x5D, 0x6F, 0x90, 0xA3, 0xA5:
		return true
	}
	return false
}

// xpads — номера подключённых геймпадов XInput.
func xpads() (out []int) {
	if pXGet.Find() != nil {
		return nil
	}
	for i := range 4 {
		var st [16]byte
		if r, _, _ := pXGet.Call(uintptr(i), uintptr(unsafe.Pointer(&st))); r == 0 {
			out = append(out, i)
		}
	}
	return
}

// knock — запасной способ Flydigi: три толчка вибрации с особыми уровнями переводят геймпад в DInput.
func knock() {
	for _, i := range xpads() {
		for _, v := range [][2]uint16{{0xaa00, 0xbb00}, {0xbb00, 0xaa00}, {0xaa00, 0xbb00}, {0, 0}} {
			pXSet.Call(uintptr(i), uintptr(unsafe.Pointer(&v)))
			time.Sleep(100 * time.Millisecond)
		}
	}
}
