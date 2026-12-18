package main

import (
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// Обычные часы Go в Windows шагают до 15 мс: подряд идущие отчёты геймпада получали одно и то же
// время, и поворот по гироскопу за такой отрезок считался нулевым. Берём счётчик точного времени.
var (
	pCounter = windows.NewLazySystemDLL("kernel32.dll").NewProc("QueryPerformanceCounter")
	clockHz  = func() (f int64) {
		windows.NewLazySystemDLL("kernel32.dll").NewProc("QueryPerformanceFrequency").Call(uintptr(unsafe.Pointer(&f)))
		return max(f, 1)
	}()
	clock0 = counter()
)

func counter() (n int64) { pCounter.Call(uintptr(unsafe.Pointer(&n))); return }

func mono() time.Duration {
	n := counter() - clock0
	return time.Duration(n/clockHz)*time.Second + time.Duration(n%clockHz*int64(time.Second)/clockHz)
}
