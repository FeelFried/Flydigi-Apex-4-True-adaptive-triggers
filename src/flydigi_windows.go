package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

// Перевод в DInput без службы Flydigi. Команду геймпаду в режиме Xbox пропускает только драйвер-фильтр
// Xbox360Filter64.sys; сама служба для этого не нужна, достаточно, чтобы драйвер был загружен.

const (
	filterName  = "Xbox360Filter64.sys"
	filterWrite = 0xC07FE004 // отправить до 32 байт на выход USB геймпада
	filterReady = 0xC07FE008 // видит ли драйвер геймпад
)

var errNoPipe = errors.New("драйвер загружен, но ещё не видел геймпад: его нужно переподключить")

// askFilter отправляет команду «перейди в DInput» прямо драйверу.
func askFilter() error {
	h, err := windows.CreateFile(u16(`\\.\XboxFilter`), windows.GENERIC_READ|windows.GENERIC_WRITE, windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE, nil, windows.OPEN_EXISTING, 0, 0)
	if err != nil {
		return err
	}
	defer windows.CloseHandle(h)
	var n, ready uint32
	if err := windows.DeviceIoControl(h, filterReady, nil, 0, (*byte)(unsafe.Pointer(&ready)), 4, &n, nil); err != nil {
		return err
	}
	if ready == 0 {
		return errNoPipe
	}
	f := xboxFrame(0x17)
	return windows.DeviceIoControl(h, filterWrite, &f[0], uint32(len(f)), nil, 0, &n, nil)
}

// FlyState — что окно показывает о службе Flydigi.
type FlyState struct {
	Found   bool   `json:"found"`   // служба установлена
	Running bool   `json:"running"` // работает сейчас
	Off     bool   `json:"off"`     // отключена
	Driver  bool   `json:"driver"`  // драйвер загружен
	Boot    bool   `json:"boot"`    // драйвер загружается вместе с Windows
	Err     string `json:"err"`
}

type service struct {
	name  string
	start uint32
	state uint32
}

const svcKey = `SYSTEM\CurrentControlSet\Services`

func look(m windows.Handle, name string) (s service, err error) {
	k, err := registry.OpenKey(registry.LOCAL_MACHINE, svcKey+`\`+name, registry.QUERY_VALUE)
	if err != nil {
		return s, err
	}
	v, _, err := k.GetIntegerValue("Start")
	k.Close()
	if err != nil {
		return s, err
	}
	h, err := windows.OpenService(m, u16(name), windows.SERVICE_QUERY_STATUS)
	if err != nil {
		return s, err
	}
	defer windows.CloseServiceHandle(h)
	var st windows.SERVICE_STATUS
	if err := windows.QueryServiceStatus(h, &st); err != nil {
		return s, err
	}
	return service{name, uint32(v), st.CurrentState}, nil
}

// findService ищет службу по её файлу: имя в системе у разных версий Space Station может отличаться.
func findService() string {
	k, err := registry.OpenKey(registry.LOCAL_MACHINE, svcKey, registry.ENUMERATE_SUB_KEYS)
	if err != nil {
		return ""
	}
	defer k.Close()
	names, _ := k.ReadSubKeyNames(-1)
	for _, n := range names {
		s, err := registry.OpenKey(registry.LOCAL_MACHINE, svcKey+`\`+n, registry.QUERY_VALUE)
		if err != nil {
			continue
		}
		p, _, _ := s.GetStringValue("ImagePath")
		s.Close()
		if strings.Contains(strings.ToLower(p), "gamecontrollerservice.exe") {
			return n
		}
	}
	return ""
}

func flyState() (f FlyState) {
	m, err := windows.OpenSCManager(nil, nil, windows.SC_MANAGER_CONNECT)
	if err != nil {
		f.Err = err.Error()
		return
	}
	defer windows.CloseServiceHandle(m)
	if n := findService(); n != "" {
		if s, err := look(m, n); err == nil {
			f.Found, f.Running, f.Off = true, s.state != windows.SERVICE_STOPPED, s.start == windows.SERVICE_DISABLED
		}
	}
	if d, err := look(m, filterName); err == nil {
		f.Driver, f.Boot = d.state == windows.SERVICE_RUNNING, d.start <= windows.SERVICE_AUTO_START
	}
	return
}

// elevate запускает эту же программу с правами администратора для одной операции.
func elevate(arg string) error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	err = windows.ShellExecute(0, u16("runas"), u16(exe), u16(arg), nil, 0)
	if err == syscall.Errno(1223) {
		return errors.New("Windows не получила разрешения, ничего не изменилось")
	}
	return err
}

func setStart(h windows.Handle, start uint32) error {
	return windows.ChangeServiceConfig(h, windows.SERVICE_NO_CHANGE, start, windows.SERVICE_NO_CHANGE, nil, nil, nil, nil, nil, nil, nil)
}

// flyOff выполняется с правами администратора: драйвер остаётся, служба выключается. Порядок важен:
// пока драйвер не готов работать один, службу не трогаем.
func flyOff() error {
	m, err := windows.OpenSCManager(nil, nil, windows.SC_MANAGER_CONNECT|windows.SC_MANAGER_CREATE_SERVICE)
	if err != nil {
		return err
	}
	defer windows.CloseServiceHandle(m)
	const access = windows.SERVICE_CHANGE_CONFIG | windows.SERVICE_QUERY_STATUS | windows.SERVICE_START | windows.SERVICE_STOP
	d, err := windows.OpenService(m, u16(filterName), access)
	if err != nil {
		sys := filepath.Join(os.Getenv("SystemRoot"), "System32", "drivers", filterName)
		if !exists(sys) {
			return fmt.Errorf("не найден драйвер %s, переустановите Space Station", filterName)
		}
		d, err = windows.CreateService(m, u16(filterName), u16(filterName), access, windows.SERVICE_KERNEL_DRIVER, windows.SERVICE_DEMAND_START, windows.SERVICE_ERROR_NORMAL, u16(sys), nil, nil, nil, nil, nil)
		if err != nil {
			return fmt.Errorf("драйвер не зарегистрировался: %w", err)
		}
	}
	defer windows.CloseServiceHandle(d)
	if err := windows.StartService(d, 0, nil); err != nil && err != windows.ERROR_SERVICE_ALREADY_RUNNING {
		return fmt.Errorf("драйвер не запустился: %w", err)
	}
	if err := setStart(d, windows.SERVICE_SYSTEM_START); err != nil {
		return fmt.Errorf("драйвер не встал на автозапуск: %w", err)
	}
	n := findService()
	if n == "" {
		return nil
	}
	s, err := windows.OpenService(m, u16(n), access)
	if err != nil {
		return err
	}
	defer windows.CloseServiceHandle(s)
	if err := setStart(s, windows.SERVICE_DISABLED); err != nil {
		return err
	}
	var st windows.SERVICE_STATUS
	windows.ControlService(s, windows.SERVICE_CONTROL_STOP, &st)
	for range 40 {
		if windows.QueryServiceStatus(s, &st) == nil && st.CurrentState == windows.SERVICE_STOPPED {
			return nil
		}
		time.Sleep(250 * time.Millisecond)
	}
	return errors.New("служба отключена, но ещё не остановилась: она пропадёт после перезагрузки")
}

// flyOn возвращает всё как было после установки Space Station.
func flyOn() error {
	m, err := windows.OpenSCManager(nil, nil, windows.SC_MANAGER_CONNECT)
	if err != nil {
		return err
	}
	defer windows.CloseServiceHandle(m)
	n := findService()
	if n == "" {
		return errors.New("служба Flydigi не найдена")
	}
	if d, err := windows.OpenService(m, u16(filterName), windows.SERVICE_CHANGE_CONFIG); err == nil {
		setStart(d, windows.SERVICE_DEMAND_START)
		windows.CloseServiceHandle(d)
	}
	s, err := windows.OpenService(m, u16(n), windows.SERVICE_CHANGE_CONFIG|windows.SERVICE_START)
	if err != nil {
		return err
	}
	defer windows.CloseServiceHandle(s)
	if err := setStart(s, windows.SERVICE_AUTO_START); err != nil {
		return err
	}
	if err := windows.StartService(s, 0, nil); err != nil && err != windows.ERROR_SERVICE_ALREADY_RUNNING {
		return err
	}
	return nil
}

// dsInstall ставит драйвер виртуального DualSense из папки Space Station, если его ещё нет. Нужны права администратора.
func dsInstall() error {
	if p, err := devPaths(dsGUID); err == nil && len(p) > 0 {
		return nil
	}
	dir := filepath.Join(os.Getenv("ProgramFiles"), "FlydigiSpaceStation", "Service")
	if n := findService(); n != "" {
		if k, err := registry.OpenKey(registry.LOCAL_MACHINE, svcKey+`\`+n, registry.QUERY_VALUE); err == nil {
			p, _, _ := k.GetStringValue("ImagePath")
			k.Close()
			p = strings.TrimPrefix(p, `"`)
			if i := strings.Index(strings.ToLower(p), ".exe"); i > 0 {
				dir = filepath.Dir(p[:i])
			}
		}
	}
	inf := filepath.Join(dir, "hiddevicedriver.inf")
	for _, f := range []string{inf, filepath.Join(dir, "hidvirtualdriver.sys"), filepath.Join(dir, "hidvirtualdriver.cat")} {
		if !exists(f) {
			return fmt.Errorf("не найден файл %s, переустановите Space Station", f)
		}
	}
	const hwid = `Nefarius\hidvirtualdriver\Gen1`
	class := windows.GUID{Data1: 0x4D36E97D, Data2: 0xE325, Data3: 0x11CE, Data4: [8]byte{0xBF, 0xC1, 0x08, 0x00, 0x2B, 0xE1, 0x03, 0x18}}
	set, err := windows.SetupDiCreateDeviceInfoListEx(&class, 0, "")
	if err != nil {
		return err
	}
	defer set.Close()
	dev, err := set.CreateDeviceInfo("System", &class, "", 0, windows.DICD_GENERATE_ID)
	if err != nil {
		return err
	}
	if err := set.SetDeviceRegistryPropertyString(dev, windows.SPDRP_HARDWAREID, hwid); err != nil {
		return err
	}
	if err := set.CallClassInstaller(windows.DIF_REGISTERDEVICE, dev); err != nil {
		return err
	}
	var reboot uint32
	r, _, e := windows.NewLazySystemDLL("newdev.dll").NewProc("UpdateDriverForPlugAndPlayDevicesW").Call(0,
		uintptr(unsafe.Pointer(u16(hwid))), uintptr(unsafe.Pointer(u16(inf))), 1, uintptr(unsafe.Pointer(&reboot)))
	if r == 0 {
		set.CallClassInstaller(windows.DIF_REMOVE, dev) // не оставляем пустое устройство
		return fmt.Errorf("Windows не установила драйвер: %w", e)
	}
	if reboot != 0 {
		return errors.New("драйвер установлен, но заработает после перезагрузки")
	}
	return nil
}

// admin обрабатывает запуск с правами администратора. true значит, что окно открывать не нужно.
func admin() bool {
	if len(os.Args) != 2 {
		return false
	}
	var err error
	switch os.Args[1] {
	case "--flydigi-off":
		err = flyOff()
	case "--flydigi-on":
		err = flyOn()
	case "--ds-driver":
		err = dsInstall()
	default:
		return false
	}
	if err != nil {
		message("Не получилось: " + err.Error() + ".")
	}
	return true
}
