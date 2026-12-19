package main

import (
	"bytes"
	"encoding/json"
	"net/http/httptest"
	"net/netip"
	"strings"
	"testing"
	"time"
)

func TestSetupAndSendClipboard(t *testing.T) {
	key := strings.Repeat("a", 32)
	name := localName(key) + ":" + port
	p := &pairing{}
	code := p.code()
	var got string
	for _, str := range []string{"192.168.0.104/24", "172.20.10.3/28", "10.25.0.6/24"} {
		ip := netip.MustParsePrefix(str)
		host := ip.Addr().String() + ":" + port
		svc := receiver(host, key, ip.Masked(), func(s string) bool { got = s; return true }, p)
		request := func(path, body, typ, origin string, status int) string {
			method := "POST"
			if path == "/" {
				method = "GET"
			}
			r := httptest.NewRequest(method, "http://"+name+path, strings.NewReader(body))
			r.Header.Set("Content-Type", typ)
			r.Header.Set("Origin", origin)
			r.RemoteAddr = ip.Masked().Addr().Next().String() + ":55555"
			w := httptest.NewRecorder()
			svc.Handler.ServeHTTP(w, r)
			if w.Code != status {
				t.Errorf("%s %s got %d expected %d", str, path, w.Code, status)
			}
			return w.Body.String()
		}
		page := request("/", "", "", "", 200)
		if !strings.Contains(page, "586c96eee2724bac9417804e1538ef12") || strings.Contains(page, key) {
			t.Error("wrong guide")
		}
		orig := "http://" + name
		b := "{\"pin\":\"" + code + "\"}"
		request("/pair", b, "application/json", "http://elsewhere", 403)
		request("/pair", "{}", "application/json", orig, 403)
		var v map[string]string
		json.Unmarshal([]byte(request("/pair", b, "application/json", orig, 200)), &v)
		if v["key"] != key {
			t.Fatal("pair")
		}
		request("/pair", b, "application/json", orig, 403)
		code = p.code()
		request("/check", "{\"key\":\""+key+"\"}", "application/json", orig, 204)
		if got != "" {
			t.Fatal("unexpected paste")
		}
		for _, val := range []string{"https://example.org/a?x=3#t", "Привет! 🌊\nСтрока 2", `{"text":"literal JSON"}`} {
			request("/send/"+key, val, "application/octet-stream", "", 204)
			if got != val {
				t.Fatal("not exact text")
			}
		}
		request("/send/"+key, "100", "image/png", "", 415)
		request("/send/"+key, "\x00bad", "", "", 400)
		request("/send/no", "x", "text/plain", "", 404)
		got = ""
	}
	p.until = time.Now().Add(-1 * time.Minute)
	if p.accept(code) {
		t.Fatal("expired pin")
	}
}
func TestMDNS(t *testing.T) {
	name := dnsName("qc-123abc.local")
	q := append([]byte{9, 7, 0, 0, 0, 1, 0, 0, 0, 0, 0, 0}, name...)
	q = append(q, 0, 1, 0, 1)
	ip := [4]byte{172, 20, 10, 3}
	for _, legacy := range []bool{false, true} {
		a, uni := answer(q, name, ip, legacy)
		if uni != legacy || !bytes.HasSuffix(a, ip[:]) || a[2] != 0x84 {
			t.Fatal("A answer")
		}
	}
	if a, _ := answer(q, dnsName("qc-xxxxxx.local"), ip, false); a != nil {
		t.Fatal("responded for another host")
	}
	if eligible("dedproxy", 53) || eligible("awdl0", 53) || !eligible("nekodrop", 53) || !eligible("Wi-Fi", 71) || !eligible("Ethernet 3", 6) {
		t.Fatal("interface choice")
	}
}
