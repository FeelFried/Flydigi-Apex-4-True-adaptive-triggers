# Apex 4 Studio

Настройка Flydigi Apex 4 без Space Station и адаптивные триггеры: по вибрации игры или эффектами DualSense.

Сборка (Go 1.24, из любой системы):

    GOOS=windows GOARCH=amd64 CGO_ENABLED=0 GOFLAGS=-mod=mod go build -trimpath -ldflags "-s -w -H windowsgui" -o Apex4Studio.exe .

Проверки: `go test ./...`, `node tests/codec.test.js`, `python3 tests/ui_test.py` (двум последним нужны файлы Space Station).

- `proto.go`, `jobs.go` — чтение, запись и проверка профиля по HID (DInput)
- `core.go` — вибрация игры → команды курков, смена эффектов
- `ds.go`, `vigem_windows.go` — виртуальный DualSense, эффекты игры → режимы Apex 4
- `usbds.go`, `usbip_windows.go` — полный DualSense со звуковой картой через драйвер usbip-win2 (устройство USB по ds5-bt-haptics и DS5Dongle, MIT)
- `sensor.go` — живы ли датчики геймпада и чем их включить
- `remap.go` — выполняет профиль геймпада: в служебных отчётах DInput он не учтён
- `icon/` — значок: `make.py` собирает из `original.ico` все размеры и `icon_windows_amd64.syso`, который `go build` вшивает сам
- `flash.go` — узнаёт в цветах игры мигание и радугу и отдаёт их геймпаду готовой анимацией
- `calm.go` — выбирает для смены цвета момент, когда игрок ничего не нажимает, и записывает в журнал паузы в отчётах
- `keyfind.go` — поиск кнопки с кружком по нажатию, чтобы назначить её на тачпад
- `light.go` — цвет DualSense → подсветка геймпада (только в рабочую память)
- `haptic.go` — звуковая вибрация → моторы; `sound_windows.go` — чтобы Windows не сменила основное звуковое устройство
- `soft.go`, `input_windows.go` — клавиатура и мышь
- `flydigi_windows.go` — перевод в DInput через драйвер Flydigi без его службы
- `visit.go` — чтение и запись профиля из режима Xbox: короткий заход в DInput и обратно
- `mode.go`, `bridge_windows.go` — DInput ↔ Xbox, виртуальный геймпад
- `ui/codec.js` — разбор профиля, `ui/app.js` — окно

Настройки, профили и копии: `%APPDATA%\Apex4Studio`.
