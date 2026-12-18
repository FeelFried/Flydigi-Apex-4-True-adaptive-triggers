package main

import (
	"errors"
	"fmt"
	"sync"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// Прямой доступ к служебному HID-каналу Flydigi (VID 04B4, коллекция FFA0).

var (
	hidDLL    = windows.NewLazySystemDLL("hid.dll")
	cfgmgr    = windows.NewLazySystemDLL("cfgmgr32.dll")
	pHidGuid  = hidDLL.NewProc("HidD_GetHidGuid")
	pPrep     = hidDLL.NewProc("HidD_GetPreparsedData")
	pFreePrep = hidDLL.NewProc("HidD_FreePreparsedData")
	pCaps     = hidDLL.NewProc("HidP_GetCaps")
	pQueue    = hidDLL.NewProc("HidD_SetNumInputBuffers")
	pListSize = cfgmgr.NewProc("CM_Get_Device_Interface_List_SizeW")
	pList     = cfgmgr.NewProc("CM_Get_Device_Interface_ListW")
)

type hidCaps struct {
	Usage, UsagePage       uint16
	InLen, OutLen, FeatLen uint16
	_                      [17]uint16
	_                      [10]uint16
}

func hidPaths() ([]string, error) {
	var guid windows.GUID
	pHidGuid.Call(uintptr(unsafe.Pointer(&guid)))
	return devPaths(guid)
}

func devPaths(guid windows.GUID) ([]string, error) {
	for range 3 {
		var n uint32
		if r, _, _ := pListSize.Call(uintptr(unsafe.Pointer(&n)), uintptr(unsafe.Pointer(&guid)), 0, 0); r != 0 {
			return nil, fmt.Errorf("список устройств недоступен, код %d", r)
		}
		if n < 2 {
			return nil, nil
		}
		buf := make([]uint16, n)
		r, _, _ := pList.Call(uintptr(unsafe.Pointer(&guid)), 0, uintptr(unsafe.Pointer(&buf[0])), uintptr(n), 0)
		if r == 0x1A { // список вырос между вызовами
			continue
		}
		if r != 0 {
			return nil, fmt.Errorf("список устройств недоступен, код %d", r)
		}
		var out []string
		for i := 0; i < len(buf) && buf[i] != 0; {
			s := windows.UTF16ToString(buf[i:])
			out = append(out, s)
			for i < len(buf) && buf[i] != 0 {
				i++
			}
			i++
		}
		return out, nil
	}
	return nil, errors.New("список устройств постоянно меняется")
}

type pad struct {
	h             windows.Handle
	inLen, outLen int
	stop          windows.Handle
	once          sync.Once
	wmu           sync.Mutex
	done          chan struct{}
}

func readCaps(h windows.Handle) (c hidCaps, err error) {
	var prep uintptr
	if r, _, _ := pPrep.Call(uintptr(h), uintptr(unsafe.Pointer(&prep))); r == 0 {
		return c, errors.New("нет описания HID")
	}
	defer pFreePrep.Call(prep)
	if r, _, _ := pCaps.Call(prep, uintptr(unsafe.Pointer(&c))); uint32(r) != 0x00110000 {
		return c, errors.New("нет описания HID")
	}
	return c, nil
}

// openPath открывает служебный канал; nil без ошибки значит, что это не он.
func openPath(path string) (*pad, error) {
	w, _ := windows.UTF16PtrFromString(path)
	share := uint32(windows.FILE_SHARE_READ | windows.FILE_SHARE_WRITE)
	probe, err := windows.CreateFile(w, 0, share, nil, windows.OPEN_EXISTING, 0, 0)
	if err != nil {
		return nil, err
	}
	caps, err := readCaps(probe)
	windows.CloseHandle(probe)
	if err != nil {
		return nil, nil
	}
	if caps.UsagePage != 0xffa0 || caps.OutLen < 12 || caps.InLen < 25 {
		return nil, nil
	}
	h, err := windows.CreateFile(w, windows.GENERIC_READ|windows.GENERIC_WRITE, share, nil, windows.OPEN_EXISTING, windows.FILE_FLAG_OVERLAPPED, 0)
	if err != nil {
		return nil, err
	}
	pQueue.Call(uintptr(h), 256)
	stop, err := windows.CreateEvent(nil, 1, 0, nil)
	if err != nil {
		windows.CloseHandle(h)
		return nil, err
	}
	return &pad{h: h, inLen: int(caps.InLen), outLen: int(caps.OutLen), stop: stop, done: make(chan struct{})}, nil
}

// io выполняет одну асинхронную операцию и не возвращается, пока ядро держит буфер.
func (p *pad) io(write bool, buf []byte, timeout uint32) (int, error) {
	ev, err := windows.CreateEvent(nil, 1, 0, nil)
	if err != nil {
		return 0, err
	}
	defer windows.CloseHandle(ev)
	ov := &windows.Overlapped{HEvent: ev}
	if write {
		err = windows.WriteFile(p.h, buf, nil, ov)
	} else {
		err = windows.ReadFile(p.h, buf, nil, ov)
	}
	if err != nil && err != windows.ERROR_IO_PENDING {
		return 0, err
	}
	var n uint32
	if err == windows.ERROR_IO_PENDING {
		r, werr := windows.WaitForMultipleObjects([]windows.Handle{ev, p.stop}, false, timeout)
		if werr != nil || r != windows.WAIT_OBJECT_0 {
			windows.CancelIoEx(p.h, ov)
			windows.GetOverlappedResult(p.h, ov, &n, true)
			if r == uint32(windows.WAIT_TIMEOUT) {
				return 0, errors.New("устройство не приняло команду вовремя")
			}
			return 0, errors.New("соединение закрыто")
		}
	}
	if err := windows.GetOverlappedResult(p.h, ov, &n, true); err != nil {
		return 0, err
	}
	return int(n), nil
}

func (p *pad) send(id byte, frame []byte) error {
	if len(frame) > p.outLen-1 {
		return errors.New("слишком длинный кадр")
	}
	buf := make([]byte, p.outLen)
	buf[0] = id
	copy(buf[1:], frame)
	p.wmu.Lock()
	defer p.wmu.Unlock()
	_, err := p.io(true, buf, 1000)
	return err
}

func (p *pad) readLoop(on func([]byte), lost func(error)) {
	defer close(p.done)
	for {
		buf := make([]byte, p.inLen)
		n, err := p.io(false, buf, windows.INFINITE)
		if err != nil {
			lost(err)
			return
		}
		if n > 1 {
			on(buf[:n])
		}
	}
}

func (p *pad) close() {
	p.once.Do(func() {
		windows.SetEvent(p.stop)
		go func() {
			select {
			case <-p.done:
			case <-time.After(3 * time.Second):
				return // поток чтения завис в драйвере: дескрипторы освободит Windows
			}
			p.wmu.Lock()
			windows.CloseHandle(p.h)
			windows.CloseHandle(p.stop)
			p.wmu.Unlock()
		}()
	})
}
