package main

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"unicode/utf16"
)

// hider — настройки драйвера HidHide.
type hider interface {
	white() ([]string, error)
	setWhite([]string) error
	black() ([]string, error)
	setBlack([]string) error
	active() (bool, error)
	setActive(bool) error
	inverse() (bool, error)
}

// journal — что именно поменяли мы. Пишется на диск до изменений, чтобы вернуть всё и после сбоя.
type journal struct {
	App       string   `json:"app"`    // добавили себя в список программ
	Ours      []string `json:"ours"`   // спрятали эти устройства
	Parked    []string `json:"parked"` // убрали на время: HidHide был выключен, и эти устройства были видны
	Before    []string `json:"before"` // список устройств до нас
	Activated bool     `json:"activated"`
}

func has(l []string, s string) bool {
	return slices.ContainsFunc(l, func(x string) bool { return strings.EqualFold(x, s) })
}

func without(l, drop []string) []string {
	out := []string{}
	for _, x := range l {
		if !has(drop, x) {
			out = append(out, x)
		}
	}
	return out
}

func saveJournal(file string, j journal) error {
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
		return err
	}
	b, _ := json.Marshal(j)
	tmp := file + ".tmp"
	if err := os.WriteFile(tmp, b, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, file)
}

// hide прячет устройства ids от всех программ, кроме app и уже разрешённых.
func hide(h hider, file, app string, ids []string) error {
	if err := restore(h, file); err != nil {
		return err
	}
	inv, err := h.inverse()
	if err != nil {
		return err
	}
	if inv {
		return errors.New("в HidHide включён обратный режим списка программ, автоматически спрятать геймпад нельзя")
	}
	w, err := h.white()
	if err != nil {
		return err
	}
	b, err := h.black()
	if err != nil {
		return err
	}
	on, err := h.active()
	if err != nil {
		return err
	}
	j := journal{Activated: !on, Before: b}
	if !has(w, app) {
		j.App = app
	}
	for _, id := range ids {
		if !has(b, id) {
			j.Ours = append(j.Ours, id)
		}
	}
	next := append(slices.Clone(b), j.Ours...)
	if !on {
		// Включение HidHide не должно заодно спрятать то, что пользователь оставил видимым.
		j.Parked = without(b, ids)
		next = slices.Clone(ids)
	}
	if err := saveJournal(file, j); err != nil {
		return err
	}
	// Сначала разрешаем себя, потом прячем: иначе можно потерять геймпад самим.
	err = func() error {
		if j.App != "" {
			if err := h.setWhite(append(slices.Clone(w), app)); err != nil {
				return err
			}
		}
		if len(j.Ours) > 0 || len(j.Parked) > 0 {
			if err := h.setBlack(next); err != nil {
				return err
			}
		}
		if !on {
			return h.setActive(true)
		}
		return nil
	}()
	if err != nil {
		restore(h, file)
	}
	return err
}

// restore отменяет только наши изменения. Чужие записи, появившиеся позже, остаются.
func restore(h hider, file string) error {
	raw, err := os.ReadFile(file)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	var j journal
	if json.Unmarshal(raw, &j) != nil {
		return os.Remove(file)
	}
	b, err := h.black()
	if err != nil {
		return err
	}
	rest := without(b, j.Ours)
	if j.Activated {
		// Кто-то ещё начал прятать устройства, пока мы работали: выключать HidHide нельзя.
		others := false
		for _, x := range rest {
			others = others || !has(j.Before, x)
		}
		if !others {
			if err := h.setActive(false); err != nil {
				return err
			}
		}
	}
	for _, x := range j.Parked {
		if !has(rest, x) {
			rest = append(rest, x)
		}
	}
	if !slices.Equal(rest, b) {
		if err := h.setBlack(rest); err != nil {
			return err
		}
	}
	if j.App != "" {
		w, err := h.white()
		if err != nil {
			return err
		}
		if has(w, j.App) {
			if err := h.setWhite(without(w, []string{j.App})); err != nil {
				return err
			}
		}
	}
	return os.Remove(file)
}

// instanceID: \\?\hid#vid_04b4&pid_2412&mi_02#8&1&0&0000#{...} → HID\VID_04B4&PID_2412&MI_02\8&1&0&0000
func instanceID(path string) string {
	s := strings.TrimPrefix(path, `\\?\`)
	if i := strings.LastIndex(s, "#{"); i >= 0 {
		s = s[:i]
	}
	return strings.ToUpper(strings.ReplaceAll(s, "#", `\`))
}

func multi(b []uint16) (out []string) {
	start := 0
	for i, c := range b {
		if c == 0 {
			if i > start {
				out = append(out, utf16s(b[start:i]))
			}
			start = i + 1
		}
	}
	return
}

func utf16s(b []uint16) string { return string(utf16.Decode(b)) }

func toMulti(l []string) []uint16 {
	var b []uint16
	for _, s := range l {
		b = append(append(b, utf16.Encode([]rune(s))...), 0)
	}
	if len(l) == 0 {
		b = append(b, 0)
	}
	return append(b, 0)
}
