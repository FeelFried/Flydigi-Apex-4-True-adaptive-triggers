package main

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

type fake struct {
	w, b []string
	a, i bool
	fail string
	n    []string
}

func (f *fake) op(s string) error {
	f.n = append(f.n, s)
	if f.fail == s {
		return errors.New(s)
	}
	return nil
}
func (f *fake) white() ([]string, error) { return slices.Clone(f.w), nil }
func (f *fake) black() ([]string, error) { return slices.Clone(f.b), nil }
func (f *fake) active() (bool, error)    { return f.a, nil }
func (f *fake) inverse() (bool, error)   { return f.i, nil }
func (f *fake) setWhite(l []string) error {
	if err := f.op("w"); err != nil {
		return err
	}
	f.w = l
	return nil
}
func (f *fake) setBlack(l []string) error {
	if err := f.op("b"); err != nil {
		return err
	}
	f.b = l
	return nil
}
func (f *fake) setActive(v bool) error {
	if err := f.op("a"); err != nil {
		return err
	}
	f.a = v
	return nil
}

var ids = []string{`HID\PAD\1`, `HID\PAD\2`}

func same(t *testing.T, f *fake, w, b []string, a bool) {
	t.Helper()
	if !slices.Equal(f.w, w) || !slices.Equal(f.b, b) || f.a != a {
		t.Fatalf("%v %v %v, нужно %v %v %v", f.w, f.b, f.a, w, b, a)
	}
}

func TestHideRestore(t *testing.T) {
	file := filepath.Join(t.TempDir(), "x", "j.json")
	// HidHide включён, в нём есть чужие записи.
	f := &fake{w: []string{"other"}, b: []string{"mouse"}, a: true}
	if err := hide(f, file, "me", ids); err != nil {
		t.Fatal(err)
	}
	same(t, f, []string{"other", "me"}, []string{"mouse", ids[0], ids[1]}, true)
	if f.n[0] != "w" {
		t.Fatal("сначала разрешаем себя")
	}
	f.b = append(f.b, "later") // другая программа добавила своё
	if err := restore(f, file); err != nil {
		t.Fatal(err)
	}
	same(t, f, []string{"other"}, []string{"mouse", "later"}, true)
	if _, err := os.Stat(file); err == nil {
		t.Fatal("журнал остался")
	}
	n := len(f.n)
	restore(f, file)
	if len(f.n) != n {
		t.Fatal("без журнала ничего не трогаем")
	}
}

func TestInactive(t *testing.T) {
	file := filepath.Join(t.TempDir(), "j.json")
	// Выключен: чужая запись mouse не должна спрятаться и должна вернуться.
	f := &fake{w: []string{"ME"}, b: []string{"mouse", ids[0]}}
	if err := hide(f, file, "me", ids); err != nil {
		t.Fatal(err)
	}
	same(t, f, []string{"ME"}, ids, true)
	// Сбой: программа запустилась заново и прячет снова.
	if err := hide(f, file, "me", ids); err != nil {
		t.Fatal(err)
	}
	same(t, f, []string{"ME"}, ids, true)
	restore(f, file)
	if f.a || len(f.b) != 2 || !has(f.b, "mouse") || !has(f.b, ids[0]) || !slices.Equal(f.w, []string{"ME"}) {
		t.Fatal(f)
	}
	// Пока работали, HidHide понадобился другому: остаётся включённым.
	f = &fake{}
	hide(f, file, "me", ids)
	f.b = append(f.b, "apex6")
	restore(f, file)
	same(t, f, []string{}, []string{"apex6"}, true)
}

func TestFailures(t *testing.T) {
	for _, op := range []string{"w", "b", "a"} {
		file := filepath.Join(t.TempDir(), "j.json")
		f := &fake{b: []string{"mouse"}, fail: op}
		if hide(f, file, "me", ids) == nil {
			t.Fatal(op)
		}
		f.fail = ""
		if err := restore(f, file); err != nil {
			t.Fatal(err)
		}
		if f.a || len(f.w) != 0 || !slices.Equal(f.b, []string{"mouse"}) {
			t.Fatal(op, f)
		}
	}
	f := &fake{i: true}
	if hide(f, filepath.Join(t.TempDir(), "j"), "me", ids) == nil || len(f.n) != 0 {
		t.Fatal("обратный режим")
	}
}

func TestText(t *testing.T) {
	if s := instanceID(`\\?\hid#vid_04b4&pid_2412&mi_02&col01#8&1a&0&0000#{4d1e55b2-f16f-11cf-88cb-001111000030}`); s != `HID\VID_04B4&PID_2412&MI_02&COL01\8&1A&0&0000` {
		t.Fatal(s)
	}
	l := []string{`\Device\HarddiskVolume3\Папка\a.exe`, "b"}
	if m := toMulti(l); !slices.Equal(multi(m), l) || m[len(m)-1] != 0 || m[len(m)-2] != 0 {
		t.Fatal(m)
	}
	if m := toMulti(nil); len(m) != 2 || len(multi(m)) != 0 {
		t.Fatal(m)
	}
}
