package main

import (
	"encoding/json"
	"net"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestAskService(t *testing.T) {
	l, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Skip(err)
	}
	defer l.Close()
	portFile = filepath.Join(t.TempDir(), "port.txt")
	os.WriteFile(portFile, []byte(" "+itoa(l.LocalAddr().(*net.UDPAddr).Port-1)+"\r\n"), 0o644)
	go askService()
	buf := make([]byte, 4096)
	ids := map[int]bool{}
	for range 17 {
		l.SetReadDeadline(time.Now().Add(2 * time.Second))
		n, _, err := l.ReadFromUDP(buf)
		if err != nil {
			t.Fatal(err)
		}
		if buf[0] != 0 || buf[1] != 3 || int(buf[2])<<8|int(buf[3]) != n-4 {
			t.Fatal(buf[:8])
		}
		var m struct {
			ActionNew  int
			ActionData string
		}
		json.Unmarshal(buf[4:n], &m)
		if m.ActionNew == 28 {
			var d struct {
				ReportId int
				Mode     string `json:"mode"`
			}
			if json.Unmarshal([]byte(m.ActionData), &d) != nil || d.Mode != "DInput" {
				t.Fatal(m)
			}
			ids[d.ReportId] = true
		}
	}
	if len(ids) != 16 {
		t.Fatal(ids)
	}
}

func itoa(n int) string { b, _ := json.Marshal(n); return string(b) }

func TestXboxFrame(t *testing.T) {
	if f := xboxFrame(0x17); len(f) != 15 || f[0] != 0xa5 || f[1] != 0x17 || f[2] != 0 || f[14] != 0xbc {
		t.Fatal(f)
	}
}
