package main

// Перевод геймпада из XInput в DInput через службу Space Station (UDP на этом компьютере).
// Пакет: тип (2 байта, старший первым), длина (2 байта), JSON.

import (
	"encoding/binary"
	"encoding/json"
	"fmt"
	"net"
	"os"
	"strconv"
	"strings"
	"time"
)

const (
	actInfo   = 24
	actDInput = 28
)

var portFile = `C:\Program Files\FlydigiSpaceStation\Service\port.txt`

func basePort() int {
	if b, err := os.ReadFile(portFile); err == nil {
		if n, err := strconv.Atoi(strings.TrimSpace(string(b))); err == nil && n > 0 && n < 65535 {
			return n
		}
	}
	return 7777
}

func packet(action int, data string) []byte {
	body, _ := json.Marshal(map[string]any{"Action": "", "ActionNew": action, "ActionParams": 0, "ActionData": data})
	p := make([]byte, 4, 4+len(body))
	binary.BigEndian.PutUint16(p, 3)
	binary.BigEndian.PutUint16(p[2:], uint16(len(body)))
	return append(p, body...)
}

// askService просит службу перевести геймпад в DInput. Номер геймпада у службы мы не знаем,
// а на чужие номера она не отвечает, поэтому перебираем первые шестнадцать.
func askService() error {
	c, err := net.DialUDP("udp4", nil, &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: basePort() + 1})
	if err != nil {
		return err
	}
	defer c.Close()
	if _, err := c.Write(packet(actInfo, "client get gamepad Info")); err != nil {
		return err
	}
	time.Sleep(300 * time.Millisecond)
	for i := range 16 {
		if _, err := c.Write(packet(actDInput, fmt.Sprintf(`{"ReportId":%d,"mode":"DInput"}`, i))); err != nil {
			return err
		}
		time.Sleep(5 * time.Millisecond)
	}
	return nil
}

// xboxFrame: служебная команда геймпаду в режиме Xbox, последний байт — сумма остальных.
func xboxFrame(cmd byte) []byte {
	f := make([]byte, 15)
	f[0], f[1] = 0xa5, cmd
	f[14] = f[0] + f[1]
	return f
}
