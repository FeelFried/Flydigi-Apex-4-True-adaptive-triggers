package main

import (
	"runtime"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// У DualSense есть своя звуковая карта, и Windows любит сделать новую карту основной.
// Запоминаем, что было основным, и возвращаем, если оно сменилось сразу после подключения.

var pCoCreate = windows.NewLazySystemDLL("ole32.dll").NewProc("CoCreateInstance")

type com struct{ vt *[32]uintptr }

func (c *com) call(i int, a ...uintptr) uintptr {
	r, _, _ := syscall.SyscallN(c.vt[i], append([]uintptr{uintptr(unsafe.Pointer(c))}, a...)...)
	return r
}

func create(class, iid windows.GUID) *com {
	var c *com
	if r, _, _ := pCoCreate.Call(uintptr(unsafe.Pointer(&class)), 0, 23, uintptr(unsafe.Pointer(&iid)), uintptr(unsafe.Pointer(&c))); int32(r) < 0 {
		return nil
	}
	return c
}

// soundDefaults — основные устройства: вывод и ввод, каждое для трёх ролей.
func soundDefaults() (out [2][3]string) {
	e := create(windows.GUID{Data1: 0xBCDE0395, Data2: 0xE52F, Data3: 0x467C, Data4: [8]byte{0x8E, 0x3D, 0xC4, 0x57, 0x92, 0x91, 0x69, 0x2E}},
		windows.GUID{Data1: 0xA95664D2, Data2: 0x9614, Data3: 0x4F35, Data4: [8]byte{0xA7, 0x46, 0xDE, 0x8D, 0xB6, 0x36, 0x17, 0xE6}})
	if e == nil {
		return
	}
	defer e.call(2)
	for f := range out {
		for r := range out[f] {
			var d *com
			if int32(e.call(4, uintptr(f), uintptr(r), uintptr(unsafe.Pointer(&d)))) < 0 || d == nil {
				continue
			}
			var id *uint16
			if int32(d.call(5, uintptr(unsafe.Pointer(&id)))) >= 0 && id != nil {
				out[f][r] = windows.UTF16PtrToString(id)
				windows.CoTaskMemFree(unsafe.Pointer(id))
			}
			d.call(2)
		}
	}
	return
}

func setSound(id string, role int) bool {
	p := create(windows.GUID{Data1: 0x870AF99C, Data2: 0x171D, Data3: 0x4F9E, Data4: [8]byte{0xAF, 0x0D, 0xE6, 0x3D, 0xF4, 0x0C, 0x2B, 0xC9}},
		windows.GUID{Data1: 0xF8679F50, Data2: 0x850A, Data3: 0x41CF, Data4: [8]byte{0x9C, 0x72, 0x43, 0x0F, 0x29, 0x02, 0x90, 0xC8}})
	if p == nil {
		return false
	}
	defer p.call(2)
	return int32(p.call(13, uintptr(unsafe.Pointer(u16(id))), uintptr(role))) >= 0
}

func withCOM(f func()) {
	done := make(chan struct{})
	go func() {
		defer close(done)
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		if windows.CoInitializeEx(0, windows.COINIT_MULTITHREADED) == nil {
			defer windows.CoUninitialize()
		}
		f()
	}()
	<-done
}

// keepSound запоминает основные устройства; возвращённая функция следит за ними первые секунды.
func keepSound() func() {
	var was [2][3]string
	withCOM(func() { was = soundDefaults() })
	return func() {
		withCOM(func() {
			var fixed [2][3]bool
			for range 24 {
				time.Sleep(250 * time.Millisecond)
				now := soundDefaults()
				for f := range now {
					for r, id := range now[f] {
						if was[f][r] != "" && id != was[f][r] && !fixed[f][r] {
							fixed[f][r] = true
							logf("звук: вернул основное устройство %d/%d, %v", f, r, setSound(was[f][r], r))
						}
					}
				}
			}
		})
	}
}
