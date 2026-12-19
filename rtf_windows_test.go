package main

import (
	"net/http/httptest"
	"net/netip"
	"strings"
	"testing"
)

const appleSample = `{\rtf1\ansi\ansicpg1252\cocoartf2822
\cocoatextscaling0\cocoaplatform1{\fonttbl\f0\fnil\fcharset0 .SFUI-Heavy;}
{\colortbl;\red255\green255\blue255;}
{\*\expandedcolortbl;;}
\pard\sl283\slmult1\pardirnatural\partightenfactor0
\f0\b\fs34 \cf0 \uc0\u1055 \u1088 \u1080 \u1074 \u1077 \u1090  \u1089  \u1072 \u1081 \u1092 \u1086 \u1085 \u1072  123}`
const sampleText = "Привет с айфона 123"

func TestRichText(t *testing.T) {
	for _, c := range []struct{ input, want string }{
		{appleSample, sampleText},
		{`{\rtf1\ansi\uc1\u1055?\u1088\'3f\u1080?\u1074?\u1077?\u1090? \u-10179?\u-9010?}`, "Привет 📎"},
		{`{\rtf1\ansi\ansicpg1251 \'cf\'f0\'e8\'e2\'e5\'f2 \emdash  Hello\par Next\tab \{x\}\\}`, "Привет — Hello\nNext\t{x}\\"},
		{`{\rtf1{\field{\*\fldinst HYPERLINK "https://example.org"}{\fldrslt Link}}{\pict 987654}{\*\junk hidden}{\v secret} ok}`, "Link ok"},
		{`{\rtf1\ansi\uc0 One\
Two \u55357 \u56562 !}`, "One\nTwo 📲!"},
		{`{\rtf1 Test {\b bold} and {\i italic}.}`, "Test bold and italic."},
		{"  https://example.com/?s=яя&b=1#test  ", "  https://example.com/?s=яя&b=1#test  "},
		{"{foo} Привет\n🌍", "{foo} Привет\n🌍"},
	} {
		got, e := plainText(c.input)
		if e != nil || got != c.want {
			t.Errorf("want %q got %q err %v", c.want, got, e)
		}
	}
	for _, bad := range []string{`{\rtf1\bin-9 stuff}`, `{\rtf1\u1234567}`, `{\rtf1{broken}`, `{\rtf1\'xx}`, `{\rtf1` + strings.Repeat("{", 129)} {
		if _, e := plainText(bad); e == nil {
			t.Error("malformed input accepted")
		}
	}
}

func testAppleSend(t *testing.T, write func(string) bool) {
	key := strings.Repeat("3", 32)
	host := "192.168.0.104:47831"
	svc := receiver(host, key, netip.MustParsePrefix("192.168.0.0/24"), write)
	for _, typ := range []string{"application/octet-stream", "text/rtf", "application/rtf", "text/plain"} {
		r := httptest.NewRequest("POST", "http://"+host+"/send/"+key, strings.NewReader(appleSample))
		r.RemoteAddr = "192.168.0.100:53331"
		r.Header.Set("Content-Type", typ)
		w := httptest.NewRecorder()
		svc.Handler.ServeHTTP(w, r)
		if w.Code != 204 {
			t.Fatalf("%s: %d", typ, w.Code)
		}
	}
}
func TestAppleRequest(t *testing.T) {
	testAppleSend(t, func(s string) bool {
		if s != sampleText {
			t.Fatalf("converted %q", s)
		}
		return true
	})
}
