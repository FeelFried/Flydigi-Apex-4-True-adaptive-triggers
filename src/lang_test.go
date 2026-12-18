package main

import "testing"

func TestNativeLang(t *testing.T) {
	setLang("en")
	if T("Выйти") != "Exit" || T("Не получилось: нет доступа.") != "Didn't work: нет доступа." || T("Что-то") != "Что-то" {
		t.Fatal(T("Выйти"), T("Не получилось: нет доступа."))
	}
	setLang("ru")
	if T("Выйти") != "Выйти" {
		t.Fatal()
	}
	c := defaults
	c.Lang = "de"
	if c.fix(); c.Lang != "" {
		t.Fatal(c.Lang)
	}
}
