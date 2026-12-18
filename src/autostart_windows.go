package main

import (
	"os"

	"golang.org/x/sys/windows/registry"
)

// autostart: "" читает состояние, "on" и "off" меняют его. Только для текущего пользователя.
func autostart(op string) (bool, error) {
	k, _, err := registry.CreateKey(registry.CURRENT_USER, `Software\Microsoft\Windows\CurrentVersion\Run`, registry.QUERY_VALUE|registry.SET_VALUE)
	if err != nil {
		return false, err
	}
	defer k.Close()
	switch op {
	case "on":
		k.DeleteValue("Apex4Haptics") // прошлая программа мешала бы этой
		exe, err := os.Executable()
		if err != nil {
			return false, err
		}
		if err := k.SetStringValue("Apex4Studio", `"`+exe+`" --tray`); err != nil {
			return false, err
		}
	case "off":
		if err := k.DeleteValue("Apex4Studio"); err != nil && err != registry.ErrNotExist {
			return false, err
		}
	}
	_, _, err = k.GetStringValue("Apex4Studio")
	return err == nil, nil
}
