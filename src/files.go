package main

import (
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

// files — копии и сохранённые профили в папке программы.
type files struct{ base string }

const keepBackups = 100

var badName = regexp.MustCompile(`[<>:"/\\|?*\x00-\x1f]`)

func (f files) dir(kind string) (string, error) {
	if kind != "backups" && kind != "profiles" {
		return "", errors.New("Неизвестная папка")
	}
	return filepath.Join(f.base, kind), nil
}

func (f files) path(kind, name string) (string, error) {
	d, err := f.dir(kind)
	if err != nil {
		return "", err
	}
	name = strings.Trim(badName.ReplaceAllString(name, "_"), " .")
	if name == "" {
		return "", errors.New("Введите имя")
	}
	if r := []rune(name); len(r) > 100 {
		name = string(r[:100])
	}
	return filepath.Join(d, name+".json"), nil
}

// list возвращает имена без расширения, свежие первыми.
func (f files) list(kind string) ([]string, error) {
	d, err := f.dir(kind)
	if err != nil {
		return nil, err
	}
	l, err := os.ReadDir(d)
	if os.IsNotExist(err) {
		return []string{}, nil
	}
	if err != nil {
		return nil, err
	}
	out := []string{}
	for _, e := range l {
		if n, ok := strings.CutSuffix(e.Name(), ".json"); ok && !e.IsDir() {
			out = append(out, n)
		}
	}
	sort.Strings(out)
	if kind == "backups" {
		sort.Sort(sort.Reverse(sort.StringSlice(out)))
	}
	return out, nil
}

func (f files) read(kind, name string) (string, error) {
	p, err := f.path(kind, name)
	if err != nil {
		return "", err
	}
	b, err := os.ReadFile(p)
	return string(b), err
}

func writeFile(p string, b []byte) error {
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return err
	}
	tmp := p + ".tmp"
	if err := os.WriteFile(tmp, b, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, p)
}

func (f files) write(kind, name, data string) error {
	p, err := f.path(kind, name)
	if err != nil {
		return err
	}
	if err := writeFile(p, []byte(data)); err != nil {
		return err
	}
	if kind == "backups" {
		l, _ := f.list(kind)
		for _, old := range l[min(len(l), keepBackups):] {
			if p, err := f.path(kind, old); err == nil {
				os.Remove(p)
			}
		}
	}
	return nil
}

func (f files) del(kind, name string) error {
	p, err := f.path(kind, name)
	if err != nil {
		return err
	}
	return os.Remove(p)
}
