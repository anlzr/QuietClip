package main

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/json"
	"fmt"
	"math/big"
	"mime"
	"net/http"
	"sync"
	"time"
)

func localName(key string) string {
	hash := sha256.Sum256([]byte("quietclip-local-name:" + key))
	return fmt.Sprintf("qc-%x.local", hash[:3])
}

type pairing struct {
	mu       sync.Mutex
	pin      string
	until    time.Time
	failures int
	report   func(string)
}

func (p *pairing) code() string {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.pin == "" || time.Now().After(p.until) {
		p.renew()
	}
	return p.pin
}
func (p *pairing) renew() {
	n, err := rand.Int(rand.Reader, big.NewInt(1000000))
	if err != nil {
		panic(err)
	}
	p.pin = fmt.Sprintf("%06d", n)
	p.until = time.Now().Add(10 * time.Minute)
	p.failures = 0
}
func (p *pairing) accept(s string) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	if len(p.pin) != 6 || time.Now().After(p.until) {
		return false
	}
	if subtle.ConstantTimeCompare([]byte(p.pin), []byte(s)) == 1 {
		p.renew()
		return true
	}
	p.failures++
	if p.failures >= 5 {
		p.renew()
	}
	return false
}
func (p *pairing) handle(w http.ResponseWriter, r *http.Request, key string) {
	typ, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
	origin := r.Header.Get("Origin")
	if typ != "application/json" || (origin != "" && origin != "http://"+r.Host) {
		w.WriteHeader(403)
		return
	}
	var input struct {
		Pin string
		Key string
	}
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 300)).Decode(&input) != nil {
		w.WriteHeader(400)
		return
	}
	if r.URL.Path == "/check" && subtle.ConstantTimeCompare([]byte(input.Key), []byte(key)) == 1 {
		if p.report != nil {
			p.report("Связь с iPhone проверена")
		}
		w.WriteHeader(204)
		return
	}
	if r.URL.Path == "/pair" && p.accept(input.Pin) {
		if p.report != nil {
			p.report("iPhone подключён")
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]string{"key": key})
		return
	}
	w.WriteHeader(403)
}
