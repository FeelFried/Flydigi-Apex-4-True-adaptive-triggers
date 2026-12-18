package main

import (
	"fmt"
	"strings"
	"sync"
	"time"
)

// Журнал обмена в памяти: по нему видно, что ответил геймпад. На диск попадает только по кнопке.
var trail struct {
	sync.Mutex
	lines []string
}

func logf(f string, a ...any) {
	trail.Lock()
	defer trail.Unlock()
	if len(trail.lines) > 6000 {
		trail.lines = append([]string{}, trail.lines[2000:]...)
	}
	trail.lines = append(trail.lines, time.Now().Format("15:04:05.000 ")+fmt.Sprintf(f, a...))
}

func logText() string {
	trail.Lock()
	defer trail.Unlock()
	return strings.Join(trail.lines, "\r\n")
}
