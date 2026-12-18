package main

import (
	"errors"
	"fmt"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
)

// Управляющее устройство HidHide: CTL_CODE(32769, 2048+n, METHOD_BUFFERED, FILE_READ_DATA).

type hhDev struct{ h windows.Handle }

var errNoHide = errors.New("HidHide не установлен, поэтому игры могут видеть оба геймпада")

func openHide() (*hhDev, error) {
	w, _ := windows.UTF16PtrFromString(`\\.\HidHide`)
	h, err := windows.CreateFile(w, windows.GENERIC_READ, windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE, nil, windows.OPEN_EXISTING, windows.FILE_ATTRIBUTE_NORMAL, 0)
	if err == windows.ERROR_FILE_NOT_FOUND || err == windows.ERROR_PATH_NOT_FOUND {
		return nil, errNoHide
	}
	if err != nil {
		return nil, fmt.Errorf("HidHide занят: закройте окно его настройки (%w)", err)
	}
	return &hhDev{h}, nil
}

func (d *hhDev) close() { windows.CloseHandle(d.h) }

func (d *hhDev) ctl(n uint32, in, out []byte) (uint32, error) {
	var ip, op *byte
	if len(in) > 0 {
		ip = &in[0]
	}
	if len(out) > 0 {
		op = &out[0]
	}
	var got uint32
	err := windows.DeviceIoControl(d.h, 32769<<16|1<<14|(2048+n)<<2, ip, uint32(len(in)), op, uint32(len(out)), &got, nil)
	return got, err
}

func (d *hhDev) list(n uint32) ([]string, error) {
	need, err := d.ctl(n, nil, nil)
	if err != nil {
		return nil, err
	}
	if need < 2 {
		return nil, nil
	}
	b := make([]uint16, need/2)
	raw := unsafe.Slice((*byte)(unsafe.Pointer(&b[0])), len(b)*2)
	if _, err := d.ctl(n, nil, raw); err != nil {
		return nil, err
	}
	return multi(b), nil
}

func (d *hhDev) setList(n uint32, l []string) error {
	b := toMulti(l)
	_, err := d.ctl(n, unsafe.Slice((*byte)(unsafe.Pointer(&b[0])), len(b)*2), nil)
	return err
}

func (d *hhDev) flag(n uint32) (bool, error) {
	b := []byte{0}
	_, err := d.ctl(n, nil, b)
	return b[0] != 0, err
}

func (d *hhDev) white() ([]string, error)  { return d.list(0) }
func (d *hhDev) setWhite(l []string) error { return d.setList(1, l) }
func (d *hhDev) black() ([]string, error)  { return d.list(2) }
func (d *hhDev) setBlack(l []string) error { return d.setList(3, l) }
func (d *hhDev) active() (bool, error)     { return d.flag(4) }
func (d *hhDev) inverse() (bool, error)    { return d.flag(6) }
func (d *hhDev) setActive(v bool) error {
	b := []byte{0}
	if v {
		b[0] = 1
	}
	_, err := d.ctl(5, b, nil)
	return err
}

// selfImage — путь программы в виде \Device\HarddiskVolume3\..., как его сравнивает HidHide.
func selfImage() (string, error) {
	b := make([]uint16, 32768)
	n := uint32(len(b))
	if err := windows.QueryFullProcessImageName(windows.CurrentProcess(), 1, &b[0], &n); err != nil {
		return "", err
	}
	return windows.UTF16ToString(b[:n]), nil
}

// padInstances — игровые и служебные коллекции геймпада. Клавиатуру и мышь, которые он изображает, не трогаем.
func padInstances() []string {
	paths, _ := hidPaths()
	out := []string{}
	for _, p := range paths {
		if !isPad(strings.ToLower(p)) {
			continue
		}
		w, _ := windows.UTF16PtrFromString(p)
		h, err := windows.CreateFile(w, 0, windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE, nil, windows.OPEN_EXISTING, 0, 0)
		if err != nil {
			continue
		}
		c, err := readCaps(h)
		windows.CloseHandle(h)
		if err == nil && (c.UsagePage == 0xffa0 || c.UsagePage == 1 && (c.Usage == 4 || c.Usage == 5 || c.Usage == 8)) {
			out = append(out, instanceID(p))
		}
	}
	return out
}

func hidePad(file string) error {
	d, err := openHide()
	if err != nil {
		return err
	}
	defer d.close()
	app, err := selfImage()
	if err != nil {
		return err
	}
	ids := padInstances()
	if len(ids) == 0 {
		return errors.New("не удалось определить, что прятать")
	}
	return hide(d, file, app, ids)
}

func showPad(file string) error {
	d, err := openHide()
	if err != nil {
		return err
	}
	defer d.close()
	return restore(d, file)
}
