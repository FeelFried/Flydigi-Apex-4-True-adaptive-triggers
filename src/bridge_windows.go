package main

import (
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

func isPad(low string) bool {
	return strings.Contains(low, "vid_04b4&pid_241") || strings.Contains(low, "vid_04b5&pid_241")
}

// State — то, что показывает окно.
type State struct {
	Pad     string     `json:"pad"`
	PadErr  string     `json:"padErr"`
	Virt    bool       `json:"virt"`
	VirtErr string     `json:"virtErr"`
	Hidden  bool       `json:"hidden"`
	HideErr string     `json:"hideErr"`
	L       byte       `json:"l"`
	R       byte       `json:"r"`
	TL      int        `json:"tl"`
	TR      int        `json:"tr"`
	Tone    int        `json:"tone"`
	Cmds    int        `json:"cmds"` // команд за последнюю секунду
	Fails   int        `json:"fails"`
	Hz      int        `json:"hz"` // отчётов геймпада в секунду
	Info    padInfo    `json:"info"`
	Conn    int        `json:"conn"`    // растёт с каждым подключением
	Xbox    bool       `json:"xbox"`    // в системе есть геймпад XInput, возможно наш
	Moving  string     `json:"moving"`  // что происходит с режимом
	Replug  bool       `json:"replug"`  // драйвер просит переподключить геймпад
	Sound   bool       `json:"sound"`   // DualSense полный, со звуковой картой
	SoundOn bool       `json:"soundOn"` // игра сейчас шлёт звук
	NoUSB   string     `json:"noUSB"`
	HL      byte       `json:"hl"`
	HR      byte       `json:"hr"`
	DS      bool       `json:"ds"` // виртуальный геймпад сейчас DualSense
	Live    bool       `json:"live"`
	Visit   bool       `json:"visit"`  // в DInput зашли ненадолго, ради профиля
	Slot    int        `json:"slot"`   // активный профиль геймпада, −1 неизвестен
	Color   string     `json:"color"`  // цвет, который просит игра
	Asleep  bool       `json:"asleep"` // датчики геймпада молчат
	Gyro    [3]float64 `json:"gyro"`   // градусов в секунду: наклон, поворот, крен
	Accel   [3]float64 `json:"accel"`  // в g
	Raw     *Report    `json:"raw"`    // что нажато, для страницы проверки
	Keys    uint32     `json:"keys"`
}

type bridge struct {
	mu      sync.Mutex
	e       Engine
	st      State
	pad     *pad
	vg      vpad
	paint   painter
	colors  int           // сколько раз игра меняла цвет
	ledWas  []byte        // подсветка из профиля, её и возвращаем
	worn    bool          // подсветка профиля во флеше испорчена, нужна запись заново
	hold    time.Duration // до этого времени подсветкой занята проба из окна
	ticks   int
	rewake  bool
	circle  bool          // кнопка с кружком сейчас нажата
	finder  *keyFinder    // окно попросило найти кнопку
	lfile   string        // подсветка профиля на случай, если программа закроется аварийно
	hush    atomic.Bool   // не засорять журнал ответами на смену цвета
	way     int           // каким способом цвет поставлен сейчас
	slot    int           // активный профиль, −1 пока не знаем
	lastIn  time.Duration // последний отчёт геймпада
	touched time.Duration // когда игрок последний раз что-то нажимал
	dcol    [3]byte       // что последним отправили прямой командой цвета
	dmax    int
	dat     time.Duration
	stall   stalls
	gap     time.Duration // самый долгий перерыв между отчётами
	sense   sensors
	prof    *profile      // профиль геймпада: в служебных отчётах он не учтён, выполняем сами
	profAt  int           // какой это профиль
	profBad int           // сколько раз подряд не прочитался
	asking  bool          // чтение профиля идёт
	recheck time.Duration // когда спросить, не сменили ли профиль на геймпаде
	out     []byte        // отчёт после профиля
	woke    int           // каким способом датчики включены сейчас
	muted   bool          // мышь геймпада заглушена
	wokeAt  time.Duration // когда пробовали в последний раз
	noUSB   string        // почему полный DualSense не создался; пусто — можно пробовать
	hap     Haptic        // звук игры → моторы
	hapMu   sync.Mutex
	hapCfg  Config
	hapAt   time.Time // когда пришёл последний звук
	probing bool
	wake    chan struct{}
	quit    chan struct{}
	ended   chan struct{}
	test    time.Time // до этого времени вибрацию задаёт окно
	cmds    int
	reports int
	jfile   string // журнал изменений HidHide
	hmu     sync.Mutex
	hidden  bool
	tried   time.Time
	svc     chan []byte // служебные ответы геймпада
	io      sync.Mutex  // одна настройка за раз
	busy    bool        // идёт чтение или запись: курки не трогаем
	trip    visit       // короткий заход в DInput ради профиля
	kick    chan struct{}
	left    bool // возврат в Xbox отправлен, геймпад вот-вот пропадёт
	manual  bool // окно попросило DInput для настройки
	back    bool // пора вернуть Xbox
	asked   time.Time
	knocks  int // сколько раз ещё можно постучать вибрацией
	soft    softState
	softAt  time.Duration
	softMu  sync.Mutex
	softOn  atomic.Bool // последний отчёт прошёл через назначения
	raw     []byte
}

func newBridge(c Config, jfile string) *bridge {
	return &bridge{jfile: jfile, lfile: filepath.Join(filepath.Dir(jfile), "led.bin"), e: Engine{cfg: c}, wake: make(chan struct{}, 1), kick: make(chan struct{}, 1), quit: make(chan struct{}), ended: make(chan struct{}), svc: make(chan []byte, 512), knocks: 1, slot: -1}
}

func (b *bridge) poke() {
	select {
	case b.wake <- struct{}{}:
	default:
	}
}

func (b *bridge) config() Config { b.mu.Lock(); defer b.mu.Unlock(); return b.e.cfg }

func (b *bridge) setConfig(c Config) {
	setLang(c.Lang)
	b.mu.Lock()
	was := b.e.cfg
	b.e.cfg = c
	b.e.refresh()
	if !was.DSSound || was.Kind != c.Kind || !was.On {
		b.noUSB = "" // настройку включили заново: пробуем ещё раз
	}
	if was.live() && !c.live() && c.Mode && !b.manual {
		b.back = true
	}
	if !was.live() && c.live() {
		b.back, b.knocks, b.asked = false, 1, time.Time{}
	}
	b.mu.Unlock()
	if was.Soft != c.Soft {
		b.letGo()
	}
	b.poke()
}

func (b *bridge) state() State {
	b.mu.Lock()
	defer b.mu.Unlock()
	s := b.st
	s.L, s.R, s.TL, s.TR = b.e.l, b.e.r, max(b.e.tr[0].sent, 0), max(b.e.tr[1].sent, 0)
	if s.TL+s.TR > 0 {
		s.Tone = max(b.e.tr[0].sentTone, b.e.tr[1].sentTone)
	}
	s.Live, s.Slot, s.Visit = b.e.cfg.live(), b.slot, (b.trip.on || b.back || b.left) && !b.manual && !b.e.cfg.live()
	if b.paint.have {
		s.Color = fmt.Sprintf("#%x", b.paint.want[:])
	}
	s.DS, s.Sound = b.vg != nil && b.vg.kind() > 0, b.vg != nil && b.vg.kind() == 2
	s.NoUSB, s.HL, s.HR, s.SoundOn = b.noUSB, b.e.hap[0], b.e.hap[1], time.Since(b.hapAt) < 300*time.Millisecond
	if b.e.cfg.Kind == 1 {
		s.TL, s.TR = b.e.tr[0].on.power(), b.e.tr[1].on.power()
	}
	if b.raw != nil {
		if r, ok := parse(b.out, [4]uint16{}); ok {
			s.Raw, s.Keys = &r, keys(b.out)
			if s.Asleep = b.sense.asleep(mono()); b.sense.awake(mono()) {
				s.Gyro, s.Accel = motion(b.raw)
			}
		}
	}
	return s
}

// letGo отпускает клавиши, которые держала программа.
func (b *bridge) letGo() {
	b.softMu.Lock()
	play(b.soft.release())
	b.softMu.Unlock()
}

// mode: "d" просит DInput для настройки, "x" возвращает Xbox.
func (b *bridge) mode(m string) {
	b.mu.Lock()
	b.manual = m == "d"
	if m == "d" {
		b.back, b.knocks, b.asked = false, 1, time.Time{}
	} else if !b.e.cfg.live() {
		b.back = true
	}
	b.mu.Unlock()
}

// reach готовит геймпад к операции из окна: если он в режиме Xbox, ненадолго переводит его в DInput.
// Вернувшуюся функцию нужно вызвать, когда операция закончится.
func (b *bridge) reach() (func(stay bool), error) {
	b.mu.Lock()
	have := b.pad != nil
	if b.trip.enter(have); !have {
		b.back, b.knocks, b.asked = false, 1, time.Time{}
	}
	b.mu.Unlock()
	done := func(stay bool) {
		b.mu.Lock()
		b.trip.leave(mono(), stay)
		b.mu.Unlock()
	}
	if have {
		return done, nil
	}
	logf("геймпад нужен в DInput для профиля")
	select {
	case b.kick <- struct{}{}:
	default:
	}
	for range 250 { // двадцать пять секунд: после возврата в Xbox геймпад появляется не сразу
		time.Sleep(100 * time.Millisecond)
		if b.current() != nil {
			time.Sleep(300 * time.Millisecond)
			return done, nil
		}
	}
	done(false)
	return nil, errors.New("Геймпад не перешёл в DInput. Проверьте, что он включён, или переключите режим на нём самом и повторите.")
}

// talk даёт служебный канал одной операции. Спокойная операция не останавливает курки.
func (b *bridge) talk(calm bool, f func(*link) error) error {
	b.io.Lock()
	defer b.io.Unlock()
	b.mu.Lock()
	p := b.pad
	b.busy = p != nil && !calm
	b.mu.Unlock()
	if p == nil {
		return errors.New("Геймпад не в режиме DInput. Переведите его и повторите.")
	}
	if !calm {
		defer func() { b.mu.Lock(); b.busy = false; b.e.refresh(); b.mu.Unlock() }()
	}
	return f(&link{send: func(x []byte) error {
		d := make([]byte, max(len(x), 11))
		copy(d, x)
		logf("> %x", x)
		return p.send(5, d)
	}, in: b.svc})
}

// shift переводит геймпад между режимами, когда это нужно.
func (b *bridge) shift() {
	b.mu.Lock()
	need := b.manual || b.e.cfg.live()
	if b.trip.over(mono(), need) && !need {
		b.back = true
	}
	p, back := b.pad, b.back
	want := b.manual || b.trip.on || b.e.cfg.Mode && b.e.cfg.live()
	soon := time.Since(b.asked) < 10*time.Second
	b.mu.Unlock()
	if p != nil {
		if back && !want {
			b.mu.Lock()
			b.back, b.left = false, true
			b.mu.Unlock()
			b.calm(p)
			logf("возвращаю Xbox")
			p.send(5, append([]byte{0xed}, make([]byte, 10)...))
		}
		return
	}
	found := len(xpads()) > 0
	b.mu.Lock()
	b.back, b.left = false, false
	b.st.Xbox, b.st.Moving = found, ""
	b.mu.Unlock()
	if !want || !found || soon {
		return
	}
	b.mu.Lock()
	b.asked, b.st.Moving = time.Now(), "Перевожу геймпад в DInput…"
	b.mu.Unlock()
	err := askFilter()
	logf("прошу драйвер перевести в DInput: %v", err)
	if err == nil && b.appears() {
		logf("геймпад появился в DInput")
		return
	}
	replug := err == errNoPipe
	err = askService()
	logf("прошу службу перевести в DInput: %v", err)
	if err == nil && b.appears() {
		logf("геймпад появился в DInput")
		return
	}
	b.mu.Lock()
	k := b.knocks
	b.knocks = 0
	b.mu.Unlock()
	if k > 0 {
		logf("служба не помогла, пробую вибрацией")
		knock()
		logf("появился: %v", b.appears())
	}
	b.mu.Lock()
	b.st.Moving = ""
	b.st.Replug = replug
	b.mu.Unlock()
}

// appears ждёт, пока Windows увидит геймпад в DInput.
func (b *bridge) appears() bool {
	for range 16 {
		select {
		case <-b.quit:
			return true
		case <-time.After(250 * time.Millisecond):
		}
		l, _ := hidPaths()
		for _, s := range l {
			if isPad(strings.ToLower(s)) {
				time.Sleep(400 * time.Millisecond)
				select {
				case b.kick <- struct{}{}: // не ждать секунду, открыть сразу
				default:
				}
				return true
			}
		}
	}
	return false
}

// calm гасит моторы и снимает эффекты, которые поставила программа.
func (b *bridge) calm(p *pad) {
	b.mu.Lock()
	woke, muted := b.woke, b.muted
	b.woke, b.muted = 0, false
	on := b.e.cfg.On || b.e.tr[0].sent > 0 || b.e.tr[1].sent > 0
	b.mu.Unlock()
	fr := [][]byte{make([]byte, 11)}
	fr[0][0] = 15
	if on {
		fr = append(fr, effFrame(1, Effect{}), effFrame(2, Effect{}))
	}
	if muted {
		fr = append(fr, []byte{0x10, 0, 0, 0})
	}
	for _, f := range append(fr, wakeOff[woke]...) {
		d := make([]byte, 11)
		copy(d, f)
		p.send(5, d)
		time.Sleep(20 * time.Millisecond)
	}
	b.unlight(p, true) // последним: после подсветки геймпад какое-то время глух
}

func (b *bridge) game(l, r byte) {
	b.mu.Lock()
	if time.Now().After(b.test) {
		b.e.vibe(l, r)
	}
	b.mu.Unlock()
	b.poke()
}

// gameDS принимает отчёт, который игра отправила виртуальному DualSense.
func (b *bridge) gameDS(rep []byte) {
	o, ok := parseDS(rep)
	if !ok {
		return
	}
	b.mu.Lock()
	if o.Light != nil {
		if !b.paint.have || b.paint.want != *o.Light {
			b.colors++
		}
		b.paint.ask(*o.Light, mono())
	}
	for i, t := range o.Trig {
		if t != nil && b.e.ds[i].fx != *t {
			b.e.ds[i].fx = *t
			logf("игра, курок %d: %x", i+1, *t)
		}
	}
	if o.Motors && time.Now().After(b.test) {
		b.e.vibe(o.L, o.R)
	}
	b.mu.Unlock()
	b.poke()
}

// sound принимает звук, который игра играет на DualSense.
func (b *bridge) sound(p []byte) {
	b.mu.Lock()
	busy := b.probing
	b.mu.Unlock()
	if !busy {
		b.feel(p)
	}
}

func (b *bridge) feel(p []byte) {
	b.hapMu.Lock()
	defer b.hapMu.Unlock()
	b.mu.Lock()
	b.hapCfg = b.e.cfg
	b.mu.Unlock()
	b.hap.cfg = &b.hapCfg
	b.hap.feed(p)
	b.mu.Lock()
	b.hapAt = time.Now()
	if b.hap.L|b.hap.R != 0 || b.e.hap != [2]byte{} {
		b.e.touch(b.hap.L, b.hap.R)
	}
	b.mu.Unlock()
}

// probe играет пробный звук через тот же преобразователь, без игры.
func (b *bridge) probe(kind int) {
	b.mu.Lock()
	busy := b.probing
	b.probing = true
	b.mu.Unlock()
	if busy {
		return
	}
	go func() {
		t := time.NewTicker(10 * time.Millisecond)
		defer t.Stop()
		for n, end := 0, false; !end; n++ {
			var p []byte
			p, end = probe(kind, n)
			b.feel(p)
			<-t.C
		}
		b.mu.Lock()
		b.probing = false
		b.mu.Unlock()
	}()
}

// tryDS ставит эффект DualSense на оба курка для проверки без игры.
func (b *bridge) tryDS(fx []int) {
	b.mu.Lock()
	for i := range b.e.ds {
		b.e.ds[i].fx = [11]byte{}
		for k, v := range fx {
			if k < 11 {
				b.e.ds[i].fx[k] = byte(v)
			}
		}
	}
	b.mu.Unlock()
	b.poke()
}

func (b *bridge) try(l, r, ms int) {
	clamp(&l, 0, 255)
	clamp(&r, 0, 255)
	clamp(&ms, 0, 5000)
	b.mu.Lock()
	b.test = time.Now().Add(time.Duration(ms) * time.Millisecond)
	b.e.vibe(byte(l), byte(r))
	b.mu.Unlock()
	b.poke()
}

// find открывает служебный канал и ждёт ответа на запрос сведений.
func (b *bridge) find() {
	paths, err := hidPaths()
	if err != nil {
		b.fail(err.Error())
		return
	}
	seen, msg := false, "Геймпад не найден."
	for _, path := range paths {
		low := strings.ToLower(path)
		if !isPad(low) {
			continue
		}
		p, err := openPath(path)
		if err != nil {
			msg = "Windows не даёт открыть геймпад: " + err.Error()
			continue
		}
		if p == nil {
			continue
		}
		seen = true
		name := make(chan string, 1)
		var got padInfo
		go p.readLoop(func(d []byte) {
			if len(d) > 1 && d[1] == 0xfe {
				b.input(p, d)
				return
			}
			if i, ok := parseInfo(d); ok {
				s := "Apex 4"
				if !isApex4(i.ID) {
					s = fmt.Sprintf("Flydigi, модель %d", i.ID)
				}
				b.mu.Lock()
				got, b.st.Info = i, i
				b.mu.Unlock()
				select {
				case name <- s:
				default:
				}
			}
			if !b.hush.Load() {
				logf("< %x", d[:min(len(d), 20)])
			}
			select {
			case b.svc <- append([]byte{}, d...):
			default:
			}
		}, func(error) { b.lost(p) })
		req := make([]byte, 11)
		req[0] = 0xec
		for i := 0; i < 10; i++ {
			p.send(5, req)
			select {
			case s := <-name:
				b.mu.Lock()
				b.pad = p
				b.st.Pad, b.st.PadErr, b.st.Fails, b.st.Moving, b.st.Replug = s, "", 0, "", false
				b.st.Info = got
				b.st.Conn++
				b.e.reset()
				b.mu.Unlock()
				return
			case <-time.After(150 * time.Millisecond):
			}
		}
		p.close()
	}
	if seen {
		msg = "Геймпад виден, но не отвечает. Включите его и закройте Space Station."
	}
	b.fail(msg)
}

func (b *bridge) fail(s string) { b.mu.Lock(); b.st.Pad, b.st.PadErr = "", s; b.mu.Unlock() }

func (b *bridge) lost(p *pad) {
	p.close()
	b.mu.Lock()
	if b.pad == p {
		b.pad, b.woke, b.muted, b.sense, b.prof, b.profBad, b.recheck = nil, 0, false, sensors{}, nil, 0, 0
		b.paint.lit, b.way, b.ledWas, b.slot, b.lastIn = false, 0, nil, -1, 0
		b.st.Pad, b.st.PadErr = "", "Геймпад отключился."
	}
	b.raw = nil
	b.mu.Unlock()
	b.letGo()
	b.poke()
}

func (b *bridge) input(p *pad, d []byte) {
	var phys [2]byte // настоящее положение курков: от него зависят эффекты
	b.mu.Lock()
	mine, vg, pd, sf, touch := b.pad == p, b.vg, b.e.cfg.Paddles, b.e.cfg.Soft, b.e.cfg.DSTouch
	b.reports++
	if mine && len(d) >= 31 {
		b.raw = d
		if b.finder != nil {
			b.finder.look(d)
		}
		if touch > 255 {
			down := keyDown(d, touch)
			if b.circle && !down {
				b.rewake = true // по этой кнопке геймпад может сам выключить датчики
			}
			b.circle = down
		}
		if !b.sense.look(d, mono()) {
			d = still(d)
		}
		if busyHands(d) {
			b.touched = mono()
		}
		phys = [2]byte{d[23], d[24]}
		if d[9]&0x40 != 0 && (d[9]&0xb0 != 0 || d[10]&1 != 0) { // Select и A, B, X, Y меняют профиль
			b.recheck = mono() + time.Second
		}
		if t := mono(); b.lastIn != 0 {
			b.stall.note(t-b.lastIn, t)
			b.gap, b.lastIn = max(b.gap, t-b.lastIn), t
		} else {
			b.lastIn = t
		}
		if b.prof != nil {
			d = b.prof.apply(d, mono())
		}
		b.out = d
	}
	b.mu.Unlock()
	if !mine {
		return
	}
	if sf.On || b.softOn.Load() {
		b.softOn.Store(sf.On)
		b.softMu.Lock()
		now := mono()
		var ev []Event
		ev, d = b.soft.step(&sf, d, (now - b.softAt).Seconds())
		b.softAt = now
		play(ev)
		b.softMu.Unlock()
	}
	if r, ok := parse(d, pd); ok {
		b.mu.Lock()
		b.e.press(phys[0], phys[1])
		b.mu.Unlock()
		if vg != nil {
			vg.send(r, d, pd, touch)
		}
	}
}

// cover прячет настоящий геймпад через HidHide, пока игры пользуются виртуальным.
func (b *bridge) cover(want bool) {
	b.hmu.Lock()
	defer b.hmu.Unlock()
	if want == b.hidden || want && time.Since(b.tried) < 10*time.Second {
		return
	}
	var err error
	if want {
		b.tried = time.Now()
		err = hidePad(b.jfile)
	} else {
		err = showPad(b.jfile)
	}
	if err == nil {
		b.hidden = want
	}
	b.mu.Lock()
	b.st.Hidden, b.st.HideErr = b.hidden, ""
	if err != nil {
		b.st.HideErr = err.Error()
	}
	b.mu.Unlock()
}

// virt держит виртуальный геймпад, только пока есть настоящий и мост включён.
func (b *bridge) virt() {
	b.mu.Lock()
	want, vg, hide, ds := b.pad != nil && b.e.cfg.live(), b.vg, b.e.cfg.Hide, b.e.cfg.Kind == 1
	kind := 0
	if ds {
		kind = 1
		if b.e.cfg.DSSound && b.noUSB == "" {
			kind = 2
		}
	}
	if !hide {
		b.st.HideErr = ""
	}
	b.mu.Unlock()
	if !hide {
		b.cover(false)
	}
	if ds && kind == 1 {
		b.mu.Lock()
		if b.noUSB == errNoUSB.Error() && haveVHCI() {
			b.noUSB = "" // драйвер поставили, пока программа работала: подхватим в следующий раз
		}
		b.mu.Unlock()
	}
	if vg != nil && (!want || vg.kind() != kind) {
		b.mu.Lock()
		b.vg, b.st.Virt = nil, false
		b.e.ds, b.e.hap = [2]dsTrig{}, [2]byte{}
		b.e.vibe(0, 0)
		b.mu.Unlock()
		// Отчёт мог начаться до того, как мы убрали ссылку: даём ему закончиться.
		time.Sleep(50 * time.Millisecond)
		vg.close()
		vg = nil
	}
	if want && vg == nil {
		var v vpad
		var err error
		if kind == 2 {
			if u, e := plugUSB(b.gameDS, b.sound, func(on bool) { logf("звуковой канал DualSense: %v", on) }); e == nil {
				v = u
			} else {
				// Без звука DualSense всё равно полезен: берём драйвер из Space Station.
				logf("полный DualSense: %v", e)
				b.mu.Lock()
				b.noUSB = e.Error()
				b.mu.Unlock()
				kind = 1
			}
		}
		if kind < 2 {
			var x *vigem
			if kind == 1 {
				x, err = plugDS(b.gameDS)
			} else {
				x, err = plugIn(b.game)
			}
			if err == nil {
				v = x
			}
		}
		b.mu.Lock()
		b.vg, b.st.Virt, b.st.VirtErr = v, err == nil, ""
		if err != nil {
			b.st.VirtErr = err.Error()
		}
		b.mu.Unlock()
		vg = v
	}
	b.motion()
	// Прячем настоящий, только когда виртуальный уже есть: иначе игра осталась бы без геймпада.
	b.cover(hide && vg != nil)
}

// watch ищет устройства, pump отправляет команды: поиск не должен задерживать вибрацию.
func (b *bridge) watch() {
	defer close(b.ended)
	// Остатки прошлого запуска, если он закончился сбоем.
	if _, err := os.Stat(b.jfile); err == nil {
		showPad(b.jfile)
	}
	for {
		b.mu.Lock()
		p := b.pad
		b.mu.Unlock()
		if p == nil {
			b.virt()
			b.find()
			b.mu.Lock()
			p = b.pad
			b.mu.Unlock()
		}
		b.virt()
		b.shift()
		b.mu.Lock()
		b.st.Cmds, b.cmds, b.st.Hz, b.reports = b.cmds, 0, b.reports, 0
		b.mu.Unlock()
		select {
		case <-b.quit:
			return
		case <-b.kick:
		case <-time.After(time.Second):
		}
	}
}

func (b *bridge) pump() {
	t := time.NewTicker(5 * time.Millisecond)
	defer t.Stop()
	for {
		select {
		case <-b.quit:
			return
		case <-b.wake:
		case <-t.C:
		}
		now := time.Now()
		b.mu.Lock()
		if !b.test.IsZero() && now.After(b.test) {
			b.test = time.Time{}
			b.e.vibe(0, 0)
		}
		if b.e.hap != [2]byte{} && now.Sub(b.hapAt) > 60*time.Millisecond {
			b.e.touch(0, 0) // звук кончился
		}
		p := b.pad
		var f [][]byte
		if p != nil && !b.busy && (b.e.cfg.live() || !b.test.IsZero() || b.e.tr[0].sent != 0 || b.e.tr[1].sent != 0 || b.e.mo[0].sent != 0 || b.e.mo[1].sent != 0) {
			f = b.e.tick(now)
		}
		b.cmds += len(f)
		b.mu.Unlock()
		for _, x := range f {
			d := make([]byte, 11)
			copy(d, x)
			if p.send(5, d) != nil {
				b.mu.Lock()
				b.st.Fails++
				b.mu.Unlock()
			}
		}
	}
}

func (b *bridge) close() {
	close(b.quit)
	<-b.ended
	b.cover(false)
	b.mu.Lock()
	p, vg, c := b.pad, b.vg, b.e.cfg
	b.pad, b.vg = nil, nil
	b.mu.Unlock()
	if vg != nil {
		time.Sleep(50 * time.Millisecond)
		vg.close()
	}
	b.letGo()
	if p != nil {
		b.calm(p)
		if c.Mode && c.live() || b.manual || b.trip.on {
			p.send(5, append([]byte{0xed}, make([]byte, 10)...))
			time.Sleep(60 * time.Millisecond)
		}
		p.close()
	}
}

// rawLog добавляет в журнал последний отчёт геймпада целиком.
func (b *bridge) rawLog() string {
	b.mu.Lock()
	d := b.raw
	b.mu.Unlock()
	if len(d) >= 31 {
		g, a := motion(d)
		logf("отчёт геймпада: %x, датчики: %.1f %.2f", d, g, a)
	}
	return logText()
}

// motion держит датчики включёнными, пока они кому-то нужны, и возвращает геймпад как был.
func (b *bridge) motion() {
	b.mu.Lock()
	p, c, now := b.pad, b.e.cfg, mono()
	ds := b.vg != nil && b.vg.kind() > 0
	need := 0
	if p != nil && (ds || c.Soft.On && c.Soft.Motion > 0) {
		need = c.Sense
	}
	mute := p != nil && ds && c.NoMouse
	use := p != nil && (b.vg != nil || c.live())
	if need == 3 && b.asking && b.prof == nil {
		b.mu.Unlock()
		return
	}
	if use && !b.asking && !b.busy {
		if b.prof == nil && b.profBad < 4 {
			b.asking = true
			go b.readProfile()
			b.mu.Unlock()
			return // сначала профиль, потом датчики
		}
	}
	if p != nil && !b.asking && !b.busy && b.recheck != 0 && now > b.recheck {
		b.recheck, b.asking = 0, true
		go b.sameProfile()
	}
	var out [][]byte
	if p != nil && !b.busy {
		if b.woke != 0 && b.woke != need {
			out = append(out, wakeOff[b.woke]...)
			b.woke, b.muted = 0, b.muted && b.woke == 1
		}
		if need != 0 && (b.woke == 0 || b.rewake && !b.sense.awake(now) || b.sense.asleep(now) && now-b.wokeAt > 30*time.Second) {
			out = append(out, wakeOn[need]...)
			b.woke, b.wokeAt, b.rewake = need, now, false
		}
		if mute != b.muted {
			out = append(out, []byte{0x10, 0, 0, 0})
			if mute {
				out[len(out)-1] = wakeOn[2][0]
			}
			b.muted = mute
		}
	}
	b.mu.Unlock()
	for _, f := range out {
		d := make([]byte, 11)
		copy(d, f)
		logf("датчики > %x: %v", f, p.send(5, d))
		time.Sleep(30 * time.Millisecond)
	}
}

// findSensors ищет способ включить датчики; занимает до восьми секунд.
func (b *bridge) findSensors() (m int, err error) {
	err = b.talk(false, func(l *link) error {
		b.mu.Lock()
		b.woke, b.muted = 0, false
		b.mu.Unlock()
		m, err = wake(l.send, func() int { b.mu.Lock(); defer b.mu.Unlock(); return b.sense.count }, time.Sleep, func(f string, a ...any) {
			logf(f, a...)
			b.mu.Lock()
			logf("отчёт: %x", b.raw)
			b.mu.Unlock()
		})
		if err == nil && m > 0 {
			b.mu.Lock()
			b.woke, b.wokeAt = m, mono()
			b.mu.Unlock()
		}
		return err
	})
	return
}

// findKey ждёт, пока на геймпаде нажмут и отпустят кнопку, у которой нет места в профиле.
func (b *bridge) findKey() (int, error) {
	f := &keyFinder{}
	b.mu.Lock()
	if b.pad == nil {
		b.mu.Unlock()
		return 0, errors.New("Геймпад не в режиме DInput.")
	}
	b.finder = f
	b.mu.Unlock()
	var was []byte
	for range 1000 {
		time.Sleep(10 * time.Millisecond)
		b.mu.Lock()
		done, d := f.done, b.raw
		b.mu.Unlock()
		if len(d) >= 31 {
			if v := []byte{d[2], d[7], d[8], d[9], d[10], d[25], d[28]}; string(v) != string(was) {
				logf("поиск кнопки: %x", d)
				was = v
			}
		}
		if done {
			break
		}
	}
	b.mu.Lock()
	b.finder = nil
	code, done := f.code, f.done
	b.mu.Unlock()
	switch {
	case done:
		return code, nil
	case code != 0:
		return 0, errors.New("Кнопка осталась нажатой. Попробуйте ещё раз: коротко нажмите и отпустите.")
	}
	return 0, errors.New("Геймпад не сообщил о нажатии. Если вы нажимали кружок, сохраните журнал на странице «Программа».")
}

// useProfile запоминает профиль, с которым геймпад сейчас работает.
func (b *bridge) useProfile(s Slot) {
	if s.Active != s.Slot {
		return
	}
	raw, _ := hex.DecodeString(s.Cfg)
	p := parseProfile(raw)
	b.mu.Lock()
	b.prof, b.profAt, b.profBad, b.slot = p, s.Slot, b.profBad+1, s.Slot
	if led, _ := hex.DecodeString(s.Led); len(led) == ledSize && b.way == 0 {
		b.ledWas = led
		if old := b.keptLed(s.Slot); old != nil && (ours(led) || worn(led, old)) {
			b.worn = !ours(led)
			b.ledWas, b.way = old, 3 // остался цвет игры с прошлого раза или то, во что он превратил подсветку
		} else {
			os.Remove(b.lfile)
		}
	}
	if p != nil {
		b.profBad = 0
	}
	b.mu.Unlock()
	logf("профиль %d для кнопок: %v", s.Slot+1, p != nil)
}

func (b *bridge) forgetProfile(slot int) {
	b.mu.Lock()
	b.prof, b.profBad, b.slot, b.ledWas, b.way, b.paint.lit = nil, 0, slot, nil, 0, false
	b.mu.Unlock()
}

func (b *bridge) readProfile() {
	var cfg, led []byte
	slot := 0
	have := false
	err := b.talk(false, func(l *link) (err error) {
		b.mu.Lock()
		have = b.prof != nil // пока ждали очереди, профиль прочитало окно
		b.mu.Unlock()
		if have {
			return nil
		}
		if slot, err = l.active(); err == nil {
			if cfg, err = l.readImage(kindCfg, slot); err == nil {
				led, err = l.readImage(kindLed, slot)
			}
		}
		return
	})
	if have {
	} else if err == nil {
		b.useProfile(Slot{Slot: slot, Active: slot, Cfg: hex.EncodeToString(cfg), Led: hex.EncodeToString(led)})
	} else {
		logf("профиль для кнопок: %v", err)
	}
	b.mu.Lock()
	if b.asking = false; err != nil {
		b.profBad++
	}
	b.mu.Unlock()
}

// sameProfile проверяет, не переключили ли профиль кнопками на геймпаде.
func (b *bridge) sameProfile() {
	slot := -1
	b.talk(true, func(l *link) (err error) { slot, err = l.active(); return })
	b.mu.Lock()
	if b.asking = false; slot >= 0 && slot != b.slot {
		b.prof, b.profBad, b.slot = nil, 0, slot
		b.way, b.paint.lit, b.ledWas = 0, false, nil // подсветка у другого профиля своя
		b.e.refresh()                                // и режим курков тоже
	}
	b.mu.Unlock()
}

// quiet — служебный канал без записи в журнал: цвет игра меняет часто.
func (b *bridge) quiet(p *pad) *link {
	return &link{send: func(x []byte) error {
		d := make([]byte, max(len(x), 11))
		copy(d, x)
		return p.send(5, d)
	}, in: b.svc}
}

// glow красит подсветку в цвет, который просит игра.
func (b *bridge) glow() {
	t := time.NewTicker(50 * time.Millisecond)
	defer t.Stop()
	for {
		select {
		case <-b.quit:
			return
		case <-t.C:
		}
		now := mono()
		b.mu.Lock()
		p, c := b.pad, b.e.cfg
		ready := p != nil && !b.busy && !b.asking && now > b.hold && b.ledWas != nil
		// Со старой прошивкой игра через приёмник подсветкой не управляет: запись цвета во флеш рвёт
		// радиосвязь, и управление пропадает на секунды. С 6.8.3.7 цвет меняется без флеша.
		// Если геймпад перешёл на приёмник с цветом игры, drop ниже один раз вернёт профиль.
		want := c.Light > 0 && (b.st.Info.Wired || b.st.Info.RAM) && b.vg != nil && b.vg.kind() > 0 && b.paint.have
		b.paint.wired, b.paint.every, b.paint.ram = true, wiredEvery, b.st.Info.RAM
		if !b.st.Info.Wired {
			b.paint.every = radioEvery
		}
		drop := ready && !b.paint.resting(now) && b.way > 0 && (!want || b.way != c.Light)
		if !drop && ready && want && flashFree(c.Light) {
			// Прямая команда дешёвая: шлём каждый новый цвет, мигалки и радуга идут как в игре.
			col := b.paint.want
			send := (b.way != c.Light || col != b.dcol || c.LightMax != b.dmax) && now-b.dat >= 40*time.Millisecond
			if send {
				if b.way != c.Light {
					logf("подсветка: прямая команда, способ %d", c.Light)
				}
				b.way, b.dcol, b.dmax, b.dat = c.Light, col, c.LightMax, now
			}
			b.mu.Unlock()
			if send {
				b.direct(p, c.Light, col, c.LightMax)
			}
			continue
		}
		col, due := [3]byte{}, false
		var loop *loopLook
		if ready && want && !drop {
			// Мигалку и радугу по-прежнему отдаём геймпаду анимацией: сам он плавно переключать
			// цвета не умеет, и частые прямые записи дают рывки. Ждать простоя по кабелю не нужно.
			b.paint.loops = c.Loop1 > 0
			col, due = b.paint.due(now, c.LightMax, true)
			loop = b.paint.loop
		}
		if due && loop == nil {
			logf("подсветка: ровный цвет %x, стоит %d мс, повторов осталось %d", col, (now-b.paint.since)/time.Millisecond, b.paint.echo)
		}
		slot, was, first := b.slot, b.ledWas, due && b.way == 0
		if due {
			b.way = c.Light
		}
		b.mu.Unlock()
		if first {
			b.keepLed(slot, was)
		}
		if drop {
			b.unlight(p, false)
		} else if due {
			if image := steady(was, col, c.LightMax, b.tick()); loop == nil {
				b.draw(p, c.Light, slot, image)
			} else {
				t, units := plan(*loop, c.Loop1, c.Loop3)
				logf("подсветка: игра повторяет цвета %x за %v, время цикла %d, геймпаду %x", loop.units, loop.turn, t, units)
				b.draw(p, c.Light, slot, looped(was, units, c.LightMax, t, b.ticks))
			}
		}
	}
}

// unlight возвращает подсветку из профиля.
func (b *bridge) unlight(p *pad, last bool) {
	b.mu.Lock()
	way, slot, was := b.way, b.slot, b.ledWas
	ram := b.st.Info.RAM && !b.worn // во флеше профиль цел, хватит вернуть цвет в память
	b.worn = false
	b.way, b.paint.lit = 0, false
	b.mu.Unlock()
	if way == 0 || slot < 0 || was == nil {
		return
	}
	done := false
	if ram {
		for try := 0; try < 3 && !done; try++ {
			if done = b.draw(p, way, slot, was); !done {
				b.io.Lock()
				b.quiet(p).deaf(6 * time.Second)
				b.io.Unlock()
			}
		}
	} else {
		done = b.heal(p, slot, was)
	}
	if done {
		os.Remove(b.lfile)
	}
	if done && last {
		// Геймпад несколько секунд не слушает команды, а нам ещё возвращать его в Xbox.
		b.io.Lock()
		b.quiet(p).deaf(6 * time.Second)
		b.io.Unlock()
	}
	logf("подсветка: вернул из профиля, способ %d", way)
	b.mu.Lock()
	b.e.refresh()
	b.mu.Unlock()
}

// keepLed сохраняет подсветку профиля на диск перед тем, как её закрасить, keptLed достаёт обратно.
func (b *bridge) keepLed(slot int, led []byte) {
	os.WriteFile(b.lfile, append([]byte{byte(slot)}, led...), 0o644)
}

func (b *bridge) keptLed(slot int) []byte {
	d, err := os.ReadFile(b.lfile)
	if err != nil || len(d) != ledSize+1 || int(d[0]) != slot {
		return nil
	}
	return d[1:]
}

func (b *bridge) tick() int { b.ticks++; return b.ticks }

// draw записывает подсветку. Если геймпад не ответил, будим его командой куркам: после неё он снова слушает.
func (b *bridge) draw(p *pad, way, slot int, image []byte) bool {
	b.io.Lock()
	defer b.io.Unlock()
	b.hush.Store(true)
	defer b.hush.Store(false)
	l := b.quiet(p)
	b.mu.Lock()
	b.gap = 0
	ram := b.st.Info.RAM
	b.mu.Unlock()
	t0 := mono()
	frames := lightFrames(way, slot, image)
	if ram {
		frames = ramFrames(slot, image)
	}
	ok := l.put(frames, 5*time.Second)
	b.mu.Lock()
	b.paint.done(ok, mono())
	b.stall.lit = mono()
	logf("подсветка: цвет %x, без флеша %v, принято %v за %d мс, отчёты замирали на %d мс", image[20:23], ram, ok, (mono()-t0)/time.Millisecond, b.gap/time.Millisecond)
	woke := b.woke
	b.mu.Unlock()
	if ok && woke > 0 { // запись выключает датчики: включаем сразу, чтобы гироскоп не замирал
		time.Sleep(30 * time.Millisecond)
		for _, f := range wakeOn[woke] {
			l.send(f)
			time.Sleep(20 * time.Millisecond)
		}
	}
	b.mu.Lock()
	if !ok {
		logf("подсветка: геймпад не ответил, способ %d", way)
		b.e.refresh()
	} else {
		b.rewake = true // первая команда могла попасть на молчание: через секунду повторим
	}
	b.mu.Unlock()
	return ok
}

// direct шлёт цвет прямой командой: без записи во флеш и без ответа от геймпада.
func (b *bridge) direct(p *pad, way int, c [3]byte, bright int) bool {
	b.io.Lock()
	err := b.quiet(p).send(directFrame(way, c, bright))
	b.io.Unlock()
	if err != nil {
		logf("подсветка: прямая команда не ушла: %v", err)
	}
	return err == nil
}

// heal записывает профиль заново вместе с настройками: цвет игры ложился во флеш поверх подсветки
// профиля и портил её, а стирает её только запись настроек.
func (b *bridge) heal(p *pad, slot int, led []byte) bool {
	b.io.Lock()
	defer b.io.Unlock()
	b.hush.Store(true)
	defer b.hush.Store(false)
	l := b.quiet(p)
	l.deaf(6 * time.Second)
	now, err := l.active()
	var cfg []byte
	if err == nil {
		cfg, err = l.readImage(kindCfg, slot)
	}
	if err == nil && !version3(cfg) {
		err = errors.New("настройки профиля не читаются")
	}
	if err == nil {
		err = l.keep(slot, cfg, led)
	}
	if err == nil && now != slot && now < slots { // чтение и запись переключают профиль: возвращаем нужный
		l.readImage(kindCfg, now)
		l.readImage(kindLed, now)
	}
	b.mu.Lock()
	b.paint.done(err == nil, mono())
	b.stall.lit, b.rewake = mono(), true
	b.mu.Unlock()
	logf("подсветка: профиль %d записан заново, ошибка: %v", slot+1, err)
	return err == nil
}

// Glimpse — что показала проба подсветки.
type Glimpse struct {
	Gap  int  `json:"gap"`  // на сколько миллисекунд замирали отчёты
	Deaf int  `json:"deaf"` // сколько геймпад не отвечал на команды
	OK   bool `json:"ok"`   // принял ли запись
}

// tryLight красит лампы выбранным способом; 0 заканчивает пробу.
// tryLoop показывает красно-синее мигание с заданным временем цикла, чтобы окно измерило его скорость.
// Ноль заканчивает замер: подсветку снова ведёт игра.
func (b *bridge) tryLoop(t int) (bool, error) {
	b.mu.Lock()
	p, slot, was, way := b.pad, b.slot, b.ledWas, b.e.cfg.Light
	next := b.paint.until // замеру лишние сбои ни к чему, поэтому отдых здесь всегда с запасом
	if b.paint.last != 0 {
		next = max(next, b.paint.last+lightEvery)
	}
	b.hold = mono() + 3*time.Minute
	if t == 0 {
		b.hold, b.paint.lit = 0, false
	}
	b.mu.Unlock()
	if t == 0 {
		return true, nil
	}
	if p == nil || was == nil || slot < 0 || way == 0 {
		return false, errors.New("Профиль геймпада ещё не прочитан. Подождите пару секунд и повторите.")
	}
	time.Sleep(max(next-mono(), 0)) // геймпад ещё занят прошлым цветом
	b.mu.Lock()
	first := b.way == 0
	b.way = way
	b.mu.Unlock()
	if first {
		b.keepLed(slot, was)
	}
	if !b.draw(p, way, slot, looped(was, blink(police().runs(), ledUnits), 80, t, b.tick())) {
		return false, errors.New("Геймпад не принял мигание. Подождите полминуты и повторите.")
	}
	return true, nil
}

func (b *bridge) tryLight(way int) (g Glimpse, err error) {
	b.mu.Lock()
	p, slot, was := b.pad, b.slot, b.ledWas
	if way == 0 {
		b.hold = 0
	} else {
		b.hold = mono() + 2*time.Minute
	}
	b.mu.Unlock()
	if p == nil || way == 0 {
		if p != nil {
			b.unlight(p, false)
		}
		return
	}
	if was == nil || slot < 0 {
		return g, errors.New("Профиль геймпада ещё не прочитан. Подождите пару секунд и повторите.")
	}
	b.mu.Lock()
	prev := b.way
	first := prev == 0
	b.way, b.gap = way, 0
	b.mu.Unlock()
	if first {
		b.keepLed(slot, was)
	}
	if way == 3 && prev == 1 {
		// Первый способ мог оставить геймпад ждать остальные куски: досылаем их, чтобы он закончил.
		b.io.Lock()
		l := b.quiet(p)
		b.hush.Store(true)
		for _, f := range ledFrames(slot, steady(was, [3]byte{255, 0, 0}, 80, b.ticks))[1:] {
			l.send(f)
			time.Sleep(6 * time.Millisecond)
		}
		logf("подсветка: после досылки ответил через %v", l.deaf(6*time.Second))
		b.hush.Store(false)
		b.io.Unlock()
	}
	col := [...][3]byte{{}, {255, 0, 0}, {0, 255, 0}, {0, 0, 255}, {0, 255, 255}, {0, 255, 255}}[way]
	var ok bool
	if flashFree(way) {
		b.mu.Lock()
		b.gap = 0
		b.dcol, b.dmax = col, 80
		b.mu.Unlock()
		ok = b.direct(p, way, col, 80)
	} else {
		ok = b.draw(p, way, slot, steady(was, col, 80, b.tick()))
	}
	b.io.Lock()
	d := b.quiet(p).deaf(6 * time.Second)
	b.io.Unlock()
	if d >= 6*time.Second {
		b.mu.Lock()
		b.e.refresh()
		b.mu.Unlock()
		b.poke()
		time.Sleep(200 * time.Millisecond)
		b.io.Lock()
		again := b.quiet(p).deaf(2 * time.Second)
		b.io.Unlock()
		logf("подсветка: после команды куркам ответил через %v", again)
	}
	time.Sleep(200 * time.Millisecond)
	b.mu.Lock()
	g.Gap, g.Deaf, g.OK = int(b.gap/time.Millisecond), int(d/time.Millisecond), ok
	b.mu.Unlock()
	logf("подсветка, способ %d: принято %v, отчёты замирали на %d мс, команды не слушал %d мс", way, ok, g.Gap, g.Deaf)
	return
}

// trueLed подменяет цвет игры настоящей подсветкой профиля, когда окно читает настройки.
func (b *bridge) trueLed(s Slot) Slot {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.way > 0 && s.Slot == b.slot && b.ledWas != nil {
		s.Led = hex.EncodeToString(b.ledWas)
	}
	return s
}

func (b *bridge) current() *pad { b.mu.Lock(); defer b.mu.Unlock(); return b.pad }

// beforeWrite готовит геймпад к записи профиля: убирает цвет игры и режим датчиков, в котором
// геймпад отвечает не на всё. fresh — подсветку сейчас перепишут, старую возвращать незачем.
func (b *bridge) beforeWrite(p *pad, fresh bool) {
	if fresh {
		b.mu.Lock()
		b.way, b.paint.lit = 0, false
		b.mu.Unlock()
		os.Remove(b.lfile)
	} else {
		b.unlight(p, false)
	}
	b.mu.Lock()
	off := wakeOff[b.woke]
	b.hold = mono() + 2*time.Second
	b.woke, b.wokeAt = 0, mono()
	b.mu.Unlock()
	b.io.Lock()
	for _, f := range off {
		b.quiet(p).send(f)
		time.Sleep(30 * time.Millisecond)
	}
	b.io.Unlock()
}

func (b *bridge) reread() {
	b.mu.Lock()
	b.prof, b.profBad, b.ledWas, b.way, b.paint.lit = nil, 0, nil, 0, false
	b.mu.Unlock()
}

func (b *bridge) isActive(slot int) bool { b.mu.Lock(); defer b.mu.Unlock(); return b.slot == slot }
