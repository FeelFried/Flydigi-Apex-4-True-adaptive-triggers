package main

import (
	"strings"
	"sync/atomic"
)

// Язык нужен Go только для того, что рисует сама Windows: меню в трее, окна сообщений и выбора файла.
// Остальной текст переводит окно (ui/lang.js).

var english atomic.Bool

func setLang(l string) {
	if l == "" {
		l = systemLang()
	}
	english.Store(l == "en")
}

var native = map[string]string{
	"Открыть":                 "Open",
	"Выйти":                   "Exit",
	"Все файлы":               "All files",
	"Профиль Apex 4 (*.json)": "Apex 4 profile (*.json)",
	"Не получилось: ":         "Didn't work: ",
	"Не удалось запустить WebView2.\nУстановите Microsoft Edge WebView2 Runtime и откройте программу снова.":                                         "Couldn't start WebView2.\nInstall Microsoft Edge WebView2 Runtime and open the program again.",
	"Сейчас работает старая программа Apex 4 Haptics. Закройте её через значок в трее и откройте Apex 4 Studio снова: вдвоём они мешают друг другу.": "The old Apex 4 Haptics program is running now. Close it from its tray icon and open Apex 4 Studio again: together they interfere with each other.",
}

// T переводит строку для окон Windows; незнакомая остаётся как есть.
func T(s string) string {
	if !english.Load() {
		return s
	}
	if e, ok := native[s]; ok {
		return e
	}
	for ru, en := range native {
		if strings.HasPrefix(s, ru) && strings.HasSuffix(ru, " ") {
			return en + s[len(ru):]
		}
	}
	return s
}
