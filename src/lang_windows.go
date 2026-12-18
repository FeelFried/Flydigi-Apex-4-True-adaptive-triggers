package main

import "golang.org/x/sys/windows"

var pUILang = windows.NewLazySystemDLL("kernel32.dll").NewProc("GetUserDefaultUILanguage")

// systemLang — язык Windows: русский или английский для всех остальных.
func systemLang() string {
	if id, _, _ := pUILang.Call(); id&0x3ff == 0x19 {
		return "ru"
	}
	return "en"
}
