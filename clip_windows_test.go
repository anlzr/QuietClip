package main

import (
	"os"
	"os/exec"
	"runtime"
	"strings"
	"syscall"
	"testing"
	"unicode/utf16"
)

// Only exercise the real clipboard in a disposable, noninteractive window station.
// Separate child process so there is no chance of affecting other tests.
func TestPrivateDesktop(t *testing.T) {
	if os.Getenv("QUIETCLIP_ISOLATED") != "1" {
		cmd := exec.Command(os.Args[0], "-test.run=^TestPrivateDesktop$", "-test.v")
		cmd.Env = append(os.Environ(), "QUIETCLIP_ISOLATED=1")
		out, err := cmd.CombinedOutput()
		t.Log(string(out))
		if err != nil {
			t.Fatal(err)
		}
		return
	}
	runtime.LockOSThread()
	station := ui("CreateWindowStationW", 0, 0, 0x000F037F, 0)
	if station == 0 || ui("SetProcessWindowStation", station) == 0 || ui("GetProcessWindowStation") != station {
		t.Fatal("private window station unavailable")
	}
	name := wide("QuietClipPrivate")
	desk := ui("CreateDesktopW", ptr(name), 0, 0, 0, 0x000F01FF, 0)
	if desk == 0 || ui("SetThreadDesktop", desk) == 0 {
		t.Fatal("private desktop unavailable")
	}
	verifyFirstRun(t, station)
	host = "qc-123abc.local:47831"
	network = "Запасной адрес     192.168.0.104:47831   •   172.20.10.3:47831"
	shownPin = "123456"
	status = "Жду первую передачу"
	hwnd := createWindow()
	if hwnd == 0 {
		t.Fatal("window unavailable")
	}
	defer ui("DestroyWindow", hwnd)
	ui("ShowWindow", hwnd, 4)
	ui("UpdateWindow", hwnd)
	for page = welcome; page <= ready; page++ {
		preview(t)
	}
	page = connectPhone
	networkReport(hwnd, update{"phone", "iPhone подключён"})
	if page != addShortcut {
		t.Fatal("pairing did not advance setup")
	}
	button(hwnd, primaryID)
	if page != tryIt {
		t.Fatal("expected test step")
	}
	button(hwnd, primaryID)
	if page != ready {
		t.Fatal("expected home screen")
	}
	button(hwnd, backID)
	if page != welcome {
		t.Fatal("expected guide")
	}

	if ui("GetProcessWindowStation") != station {
		t.Fatal("isolation lost")
	}
	s := "Строка 📲\nhttps://example.org/?x=1&z=2#q"
	write := func(value string) bool {
		pending <- value
		return ui("SendMessageW", hwnd, pasteMsg, 0, 0) == 1
	}
	if !write(s) {
		t.Fatal("write failed")
	}
	checkClip(t, hwnd, s)
	testAppleSend(t, write)
	checkClip(t, hwnd, sampleText)
	t.Log("iOS rich text -> HTTP handler -> Windows clipboard: " + sampleText)
}

func checkClip(t *testing.T, hwnd uintptr, s string) {
	if ui("OpenClipboard", hwnd) == 0 {
		t.Fatal("open failed")
	}
	defer ui("CloseClipboard")
	h := ui("GetClipboardData", 13)
	src := call(kernel, "GlobalLock", h)
	if src == 0 {
		t.Fatal("lock failed")
	}
	defer call(kernel, "GlobalUnlock", h)
	want := strings.ReplaceAll(s, "\n", "\r\n")
	buf := make([]uint16, len(utf16.Encode([]rune(want)))+1)
	call(kernel, "RtlMoveMemory", ptr(&buf[0]), src, uintptr(len(buf)*2))
	if syscall.UTF16ToString(buf) != want {
		t.Fatal("readback mismatch")
	}
	t.Log("private clipboard / Cyrillic, emoji, CRLF and URL OK")
}
