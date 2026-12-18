package main

import (
	"path/filepath"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	user32     = windows.NewLazySystemDLL("user32.dll")
	shell32    = windows.NewLazySystemDLL("shell32.dll")
	dwmapi     = windows.NewLazySystemDLL("dwmapi.dll")
	comdlg     = windows.NewLazySystemDLL("comdlg32.dll")
	pCallWnd   = user32.NewProc("CallWindowProcW")
	pSetLong   = user32.NewProc("SetWindowLongPtrW")
	pShow      = user32.NewProc("ShowWindow")
	pFront     = user32.NewProc("SetForegroundWindow")
	pForeg     = user32.NewProc("GetForegroundWindow")
	pMenu      = user32.NewProc("CreatePopupMenu")
	pAppend    = user32.NewProc("AppendMenuW")
	pTrack     = user32.NewProc("TrackPopupMenu")
	pDestroyM  = user32.NewProc("DestroyMenu")
	pCursor    = user32.NewProc("GetCursorPos")
	pMsgBox    = user32.NewProc("MessageBoxW")
	pFind      = user32.NewProc("FindWindowW")
	pPost      = user32.NewProc("PostMessageW")
	pRegMsg    = user32.NewProc("RegisterWindowMessageW")
	pLoadIcon  = user32.NewProc("LoadIconW")
	pLoadImage = user32.NewProc("LoadImageW")
	pMetrics   = user32.NewProc("GetSystemMetrics")
	pSendMsg   = user32.NewProc("SendMessageW")
	pNotify    = shell32.NewProc("Shell_NotifyIconW")
	pDwm       = dwmapi.NewProc("DwmSetWindowAttribute")
	pSave      = comdlg.NewProc("GetSaveFileNameW")
	pOpen      = comdlg.NewProc("GetOpenFileNameW")
)

const (
	appTitle = "Apex 4 Studio"
	wmTray   = 0x8000 + 21
	wmShowMe = 0x8000 + 22
)

type notifyIcon struct {
	Size             uint32
	Wnd              uintptr
	ID, Flags, Msg   uint32
	Icon             uintptr
	Tip              [128]uint16
	State, StateMask uint32
	Info             [256]uint16
	Version          uint32
	InfoTitle        [64]uint16
	InfoFlags        uint32
	Guid             windows.GUID
	BalloonIcon      uintptr
}

type shell struct {
	hwnd       uintptr
	prev       uintptr
	taskbarMsg uint32
	hideOnX    func() bool
	onQuit     func()
	onEnd      func() // Windows завершает сеанс
	quitting   bool
}

func u16(s string) *uint16 { p, _ := windows.UTF16PtrFromString(s); return p }

func (s *shell) attach(hwnd uintptr) {
	s.hwnd = hwnd
	m, _, _ := pRegMsg.Call(uintptr(unsafe.Pointer(u16("TaskbarCreated"))))
	s.taskbarMsg = uint32(m)
	s.prev, _, _ = pSetLong.Call(hwnd, ^uintptr(3), windows.NewCallback(s.proc)) // GWLP_WNDPROC = -4
	dark := int32(1)
	pDwm.Call(hwnd, 20, uintptr(unsafe.Pointer(&dark)), 4)
	s.tray(0)
}

func (s *shell) icon() uintptr {
	var self windows.Handle
	windows.GetModuleHandleEx(0, nil, &self)
	w, _, _ := pMetrics.Call(49) // размер значка в трее
	if h, _, _ := pLoadImage.Call(uintptr(self), 1, 1, w, w, 0x8000); h != 0 {
		return h
	}
	h, _, _ := pLoadIcon.Call(0, 32512)
	return h
}

func (s *shell) tray(op uintptr) {
	n := notifyIcon{Wnd: s.hwnd, ID: 1, Flags: 7, Msg: wmTray, Icon: s.icon()}
	n.Size = uint32(unsafe.Sizeof(n))
	copy(n.Tip[:], windows.StringToUTF16(appTitle))
	pNotify.Call(op, uintptr(unsafe.Pointer(&n)))
}

func (s *shell) show() {
	pShow.Call(s.hwnd, 9)
	pFront.Call(s.hwnd)
}

func (s *shell) quit() {
	if s.quitting {
		return
	}
	s.quitting = true
	s.onQuit()
	s.tray(2)
	pPost.Call(s.hwnd, 0x0010, 0, 0)
}

func (s *shell) proc(hwnd, msg, wp, lp uintptr) uintptr {
	switch uint32(msg) {
	case 0x0010: // WM_CLOSE
		if !s.quitting {
			if s.hideOnX() {
				pShow.Call(hwnd, 0)
			} else {
				s.quit()
			}
			return 0
		}
	case 0x0016: // WM_ENDSESSION
		if wp != 0 && s.onEnd != nil {
			s.onEnd()
		}
	case wmShowMe:
		s.show()
		return 0
	case wmTray:
		switch lp & 0xffff {
		case 0x0202: // левая кнопка
			s.show()
		case 0x0205: // правая кнопка
			s.menu()
		}
		return 0
	case s.taskbarMsg:
		if s.taskbarMsg != 0 {
			s.tray(0)
		}
	}
	r, _, _ := pCallWnd.Call(s.prev, hwnd, msg, wp, lp)
	return r
}

func (s *shell) menu() {
	m, _, _ := pMenu.Call()
	pAppend.Call(m, 0, 1, uintptr(unsafe.Pointer(u16(T("Открыть")))))
	pAppend.Call(m, 0, 2, uintptr(unsafe.Pointer(u16(T("Выйти")))))
	var pt struct{ X, Y int32 }
	pCursor.Call(uintptr(unsafe.Pointer(&pt)))
	pFront.Call(s.hwnd)
	c, _, _ := pTrack.Call(m, 0x0100, uintptr(pt.X), uintptr(pt.Y), 0, s.hwnd, 0)
	pDestroyM.Call(m)
	switch c {
	case 1:
		s.show()
	case 2:
		s.quit()
	}
}

func message(text string) {
	pMsgBox.Call(0, uintptr(unsafe.Pointer(u16(T(text)))), uintptr(unsafe.Pointer(u16(appTitle))), 0x30)
}

// foregroundExe возвращает имя программы, окно которой сейчас активно.
func foregroundExe() string {
	h, _, _ := pForeg.Call()
	if h == 0 {
		return ""
	}
	var pid uint32
	windows.GetWindowThreadProcessId(windows.HWND(h), &pid)
	p, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pid)
	if err != nil {
		return ""
	}
	defer windows.CloseHandle(p)
	buf := make([]uint16, 1024)
	n := uint32(len(buf))
	if windows.QueryFullProcessImageName(p, 0, &buf[0], &n) != nil {
		return ""
	}
	return strings.ToLower(filepath.Base(windows.UTF16ToString(buf[:n])))
}

type openFileName struct {
	Size                   uint32
	Owner, Inst            uintptr
	Filter, Custom         *uint16
	MaxCustom, FilterIndex uint32
	File                   *uint16
	MaxFile                uint32
	FileTitle              *uint16
	MaxFileTitle           uint32
	InitDir, Title         *uint16
	Flags                  uint32
	FileOffset, FileExt    uint16
	DefExt                 *uint16
	CustData, Hook         uintptr
	Template               *uint16
	Reserved               uintptr
	Reserved2, FlagsEx     uint32
}

func fileDialog(owner uintptr, save bool, name string) string {
	buf := make([]uint16, 2048)
	copy(buf, windows.StringToUTF16(name))
	filter := []uint16{}
	for _, s := range []string{T("Профиль Apex 4 (*.json)"), "*.json", T("Все файлы"), "*.*"} {
		filter = append(filter, windows.StringToUTF16(s)...)
	}
	filter = append(filter, 0)
	o := openFileName{Owner: owner, Filter: &filter[0], FilterIndex: 1, File: &buf[0], MaxFile: uint32(len(buf)), DefExt: u16("json")}
	o.Size = uint32(unsafe.Sizeof(o))
	proc := pOpen
	o.Flags = 0x00080000 | 0x8 | 0x1000 // explorer, не менять каталог, файл существует
	if save {
		proc = pSave
		o.Flags = 0x00080000 | 0x8 | 0x2 // спросить о перезаписи
	}
	if r, _, _ := proc.Call(uintptr(unsafe.Pointer(&o))); r == 0 {
		return ""
	}
	return windows.UTF16ToString(buf)
}

func singleInstance() bool {
	if _, err := windows.CreateMutex(nil, false, u16(`Local\Apex4Haptics.Single`)); err == windows.ERROR_ALREADY_EXISTS {
		message("Сейчас работает старая программа Apex 4 Haptics. Закройте её через значок в трее и откройте Apex 4 Studio снова: вдвоём они мешают друг другу.")
		return false
	}
	_, err := windows.CreateMutex(nil, false, u16(`Local\Apex4Studio.Single`))
	if err == windows.ERROR_ALREADY_EXISTS {
		if h, _, _ := pFind.Call(0, uintptr(unsafe.Pointer(u16(appTitle)))); h != 0 {
			pPost.Call(h, wmShowMe, 0, 0)
		}
		return false
	}
	return true
}
