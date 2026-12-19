package main

import (
	"crypto/rand"
	"crypto/subtle"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"net/netip"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"
)

//go:embed phone.html
var phonePage []byte

const limit = 256 << 10
const port = "47831"

func loadKey(dir string) (string, error) {
	file := filepath.Join(dir, "pair.key")
	b, err := os.ReadFile(file)
	if err == nil {
		if _, err := hex.DecodeString(string(b)); len(b) != 32 || err != nil {
			return "", errors.New("Некорректный ключ. Удалите pair.key и запустите программу снова.")
		}
		return string(b), nil
	}
	if !os.IsNotExist(err) {
		return "", err
	}
	if err = os.MkdirAll(dir, 0700); err != nil {
		return "", err
	}
	k := make([]byte, 16)
	rand.Read(k)
	key := hex.EncodeToString(k)
	f, err := os.OpenFile(file, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return "", err
	}
	_, err = f.WriteString(key)
	closeErr := f.Close()
	if err != nil {
		return "", err
	}
	return key, closeErr
}

func receiver(host, key string, subnet netip.Prefix, copyText func(string) bool, config ...*pairing) *http.Server {
	p := &pairing{}
	if len(config) > 0 {
		p = config[0]
	}
	return &http.Server{Addr: host, ReadHeaderTimeout: 4 * time.Second, ReadTimeout: 8 * time.Second, WriteTimeout: 10 * time.Second, IdleTimeout: 5 * time.Second, MaxHeaderBytes: 8192, Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Content-Security-Policy", "default-src 'none'; connect-src 'self'; script-src 'unsafe-inline'; style-src 'unsafe-inline'; frame-ancestors 'none'; form-action 'none'")
		addr, err := netip.ParseAddrPort(r.RemoteAddr)
		if err != nil || !subnet.Contains(addr.Addr().Unmap()) || (!strings.EqualFold(r.Host, host) && !strings.EqualFold(r.Host, localName(key)+":"+port)) || r.URL.RawQuery != "" {
			http.NotFound(w, r)
			return
		}
		if r.Method == "GET" && (r.URL.Path == "/setup" || r.URL.Path == "/") {
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			w.Write(phonePage)
			if p.report != nil && addr.Addr().String()+":"+port != host {
				p.report("Страница открыта на телефоне")
			}
			return
		}
		if r.Method == "POST" && (r.URL.Path == "/pair" || r.URL.Path == "/check") {
			p.handle(w, r, key)
			return
		}
		raw := subtle.ConstantTimeCompare([]byte(r.URL.Path), []byte("/send/"+key)) == 1
		if r.Method != "POST" || (!raw && subtle.ConstantTimeCompare([]byte(r.URL.Path), []byte("/"+key)) != 1) || r.Header.Get("Origin") != "" {
			http.NotFound(w, r)
			return
		}
		typ, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
		if (!raw && (err != nil || typ != "application/json")) || (raw && (strings.HasPrefix(typ, "image/") || strings.HasPrefix(typ, "video/") || strings.HasPrefix(typ, "audio/") || typ == "application/pdf")) {
			w.WriteHeader(415)
			return
		}
		select {
		case busy <- struct{}{}:
			defer func() { <-busy }()
		default:
			w.WriteHeader(429)
			return
		}
		data, err := io.ReadAll(http.MaxBytesReader(w, r.Body, limit))
		if err != nil {
			w.WriteHeader(413)
			return
		}
		var body struct {
			Text string `json:"text"`
		}
		if raw {
			body.Text = strings.TrimPrefix(string(data), "\ufeff")
		} else if json.Unmarshal(data, &body) != nil {
			w.WriteHeader(400)
			return
		}
		if !utf8.Valid(data) || strings.ContainsRune(body.Text, 0) {
			http.Error(w, "Нужно текстовое поле text", 400)
			return
		}
		body.Text, err = plainText(body.Text)
		if err != nil || body.Text == "" || strings.ContainsRune(body.Text, 0) {
			http.Error(w, "Не удалось получить текст", 400)
			return
		}
		if !copyText(body.Text) {
			http.Error(w, "Буфер занят. Попробуйте ещё раз.", 503)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})}
}

var busy = make(chan struct{}, 1)
