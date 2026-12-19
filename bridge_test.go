package main

import (
	"context"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestReceive(t *testing.T) {
	dir := t.TempDir()
	key, err := loadKey(dir)
	if err != nil {
		t.Fatal(err)
	}
	key2, err := loadKey(dir)
	if err != nil || len(key) != 32 || key2 != key {
		t.Fatal("pairing")
	}
	l, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	host := l.Addr().String()
	var got atomic.Value
	server := receiver(host, key, netip.MustParsePrefix("127.0.0.0/8"), func(s string) bool {
		if s == "busy" {
			return false
		}
		got.Store(s)
		return true
	})
	go server.Serve(l)
	defer server.Shutdown(context.Background())
	client := http.Client{Timeout: 4 * time.Second}
	base := "http://" + host + "/"
	path := "/" + key
	for _, c := range []struct {
		name, method, target, body, typ, origin string
		code                                    int
		expect                                  string
	}{
		{"guide", "GET", "/setup", "", "", "", 200, ""},
		{"read", "GET", path, "", "", "", 404, ""},
		{"key", "POST", "/wrong", `{"text":"oops"}`, "application/json", "", 404, ""},
		{"origin", "POST", path, `{"text":"oops"}`, "application/json", "https://example.org", 404, ""},
		{"type", "POST", path, "x", "text/plain", "", 415, ""},
		{"wrong", "POST", path, `{"text":123}`, "application/json", "", 400, ""},
		{"empty", "POST", path, `{"text":""}`, "application/json", "", 400, ""},
		{"null", "POST", path, `{"text":"x\u0000y"}`, "application/json", "", 400, ""},
		{"too big", "POST", path, strings.Repeat("X", limit+1), "application/json", "", 413, ""},
		{"busy", "POST", path, `{"text":"busy"}`, "application/json", "", 503, ""},
		{"link", "POST", path, `{"text":"https://example.org/?x=1&b=2#top"}`, "application/json", "", 204, "https://example.org/?x=1&b=2#top"},
		{"text", "POST", path, `{"text":"  Привет!📱\nмир  "}`, "application/json; charset=utf-8", "", 204, "  Привет!📱\nмир  "},
	} {
		t.Run(c.name, func(t *testing.T) {
			got.Store("")
			req, _ := http.NewRequest(c.method, base+c.target[1:], strings.NewReader(c.body))
			req.Header.Set("Content-Type", c.typ)
			req.Header.Set("Origin", c.origin)
			resp, err := client.Do(req)
			if err != nil {
				t.Fatal(err)
			}
			defer resp.Body.Close()
			content, _ := io.ReadAll(resp.Body)
			if resp.StatusCode != c.code || got.Load() != c.expect || strings.Contains(string(content), key) {
				t.Errorf("status %d copy %v", resp.StatusCode, got.Load())
			}
		})
	}
	req := httptest.NewRequest("POST", base+key, strings.NewReader(`{"text":"x"}`))
	req.RemoteAddr = "10.0.0.1:5000"
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	server.Handler.ServeHTTP(w, req)
	if w.Code != 404 {
		t.Error("wrong network")
	}
}
