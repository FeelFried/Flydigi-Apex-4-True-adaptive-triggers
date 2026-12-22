package main

import (
	"embed"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	webview2 "github.com/jchv/go-webview2"
)

//go:embed ui
var ui embed.FS

// page собирает окно из файлов папки ui в один документ.
func page() string {
	get := func(n string) string { b, _ := ui.ReadFile("ui/" + n); return string(b) }
	p := strings.Replace(get("index.html"), "/*CSS*/", get("app.css"), 1)
	return strings.Replace(p, "/*JS*/", get("lang.js")+"\n"+get("codec.js")+"\n"+get("app.js"), 1)
}

func js(v any) string { b, _ := json.Marshal(v); return string(b) }

func main() {
	runtime.LockOSThread()
	setLang("")
	if admin() {
		return
	}
	if !singleInstance() {
		return
	}
	old := filepath.Join(os.Getenv("APPDATA"), "Apex4Haptics")
	base := filepath.Join(os.Getenv("APPDATA"), "Apex4Studio")
	file := filepath.Join(base, "settings.json")
	cfg := defaults
	b0, err := os.ReadFile(file)
	if err != nil { // настройки курков из прошлой программы
		b0, err = os.ReadFile(filepath.Join(old, "settings.json"))
	}
	if err == nil {
		b := b0
		if json.Unmarshal(b, &cfg) != nil {
			cfg = defaults
		}
	}
	cfg.fix()
	setLang(cfg.Lang)
	w := webview2.NewWithOptions(webview2.WebViewOptions{
		DataPath: filepath.Join(os.Getenv("LOCALAPPDATA"), "Apex4Studio"), AutoFocus: true,
		WindowOptions: webview2.WindowOptions{Title: appTitle, Width: 1180, Height: 860, IconId: 1, Center: true},
	})
	if w == nil {
		message("Не удалось запустить WebView2.\nУстановите Microsoft Edge WebView2 Runtime и откройте программу снова.")
		return
	}
	w.SetSize(760, 560, webview2.HintMin)
	// Прошлая программа могла закончиться сбоем и оставить геймпад спрятанным.
	if j := filepath.Join(old, "hidhide.json"); exists(j) {
		showPad(j)
	}
	b, fs := newBridge(cfg, filepath.Join(base, "hidhide.json")), files{base}
	sh := &shell{hideOnX: func() bool { return b.config().Tray }, onQuit: func() {}, onEnd: func() { b.cover(false) }}
	sh.attach(uintptr(w.Window()))
	w.Bind("nState", b.state)
	w.Bind("nConfig", b.config)
	w.Bind("nDefaults", func() Config { return defaults })
	w.Bind("nSet", func(c Config) error {
		c.fix()
		b.setConfig(c)
		return writeFile(file, []byte(js(c)))
	})
	// Работа с геймпадом идёт в стороне, чтобы окно не замирало; ответ приходит в __job.
	w.Bind("nJob", func(id int, op string, x want) {
		go func() {
			var res any
			var err error
			if op == "sensors" {
				res, err = b.findSensors()
			} else if op == "key" {
				res, err = b.findKey()
			} else if op == "blink" {
				res, err = b.tryLoop(min(max(x.Slot, 0), 100))
			} else if op == "light" {
				res, err = b.tryLight(min(max(x.Slot, 0), 5))
			} else {
				done, e := b.reach()
				if e != nil {
					logf("%s: %v", op, e)
					w.Dispatch(func() { w.Eval("window.__job(" + js(id) + "," + js(e.Error()) + ",null)") })
					return
				}
				defer func() { done(op == "calibrate" && x.On && err == nil) }()
				if op == "write" || op == "activate" {
					if p := b.current(); p != nil {
						b.mu.Lock()
						b.hold = mono() + time.Second
						b.mu.Unlock()
						b.beforeWrite(p, op == "write" && x.Led != x.Was.Led && x.Was.Slot == x.Slot && b.isActive(x.Slot))
					}
				}
				err = b.talk(op == "active", func(l *link) (err error) { res, err = job(l, fs, op, x); return })
				if s, ok := res.(Slot); ok && err == nil {
					b.useProfile(s)
					s = b.trueLed(s)
					res = s
					if op == "write" {
						b.mu.Lock()
						b.woke = 0 // запись могла выключить датчики
						b.mu.Unlock()
					}
				} else if op == "write" {
					b.reread() // что-то могло записаться: прежним данным не верим
				} else if op == "activate" && err == nil {
					b.forgetProfile(x.Slot)
				} else if n, ok := res.(int); ok && err == nil {
					b.mu.Lock()
					same := n == b.slot
					b.mu.Unlock()
					if !same {
						b.forgetProfile(n)
					}
				}
			}
			msg := ""
			if err != nil {
				msg = err.Error()
			}
			logf("%s: %s", op, msg)
			out := "window.__job(" + js(id) + "," + js(msg) + "," + js(res) + ")"
			w.Dispatch(func() { w.Eval(out) })
		}()
	})
	w.Bind("nMode", b.mode)
	w.Bind("nLog", b.rawLog)
	w.Bind("nFly", flyState)
	w.Bind("nFlySet", func(on bool) error {
		if on {
			return elevate("--flydigi-on")
		}
		return elevate("--flydigi-off")
	})
	w.Bind("nDS", func() error { return elevate("--ds-driver") })
	w.Bind("nList", fs.list)
	w.Bind("nRead", fs.read)
	w.Bind("nWrite", fs.write)
	w.Bind("nDelete", fs.del)
	w.Bind("nExport", func(name, data string) (bool, error) {
		p := fileDialog(uintptr(w.Window()), true, name)
		if p == "" {
			return false, nil
		}
		return true, os.WriteFile(p, []byte(data), 0o644)
	})
	w.Bind("nTry", b.try)
	w.Bind("nTryDS", b.tryDS)
	w.Bind("nFeel", b.probe)
	w.Bind("nAutostart", autostart)
	w.SetHtml(page())
	go b.watch()
	go b.pump()
	go b.glow()
	for _, s := range os.Args[1:] {
		if s == "--tray" {
			pShow.Call(sh.hwnd, 0)
		}
	}
	w.Run()
	b.close()
}

func exists(p string) bool { _, err := os.Stat(p); return err == nil }
