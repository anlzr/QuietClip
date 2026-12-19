package main

import (
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
	"unsafe"
)

// Smoke-test the extracted executable on the existing test-only window station.
// It starts with a fresh data folder and stops before requesting any network access.
func verifyFirstRun(t *testing.T, station uintptr) {
	exe := os.Getenv("QUIETCLIP_RELEASE_TEST")
	if exe == "" {
		return
	}
	exe, err := filepath.Abs(exe)
	if err != nil {
		t.Fatal(err)
	}
	var name [512]uint16
	var n uint32
	if ui("GetUserObjectInformationW", station, 2, ptr(&name[0]), 1024, ptr(&n)) == 0 {
		t.Fatal("station name")
	}
	st := syscall.UTF16ToString(name[:])
	if st == "" || strings.EqualFold(st, "WinSta0") {
		t.Fatal("interactive desktop")
	}
	dir := t.TempDir()
	t.Setenv("LOCALAPPDATA", dir)
	si := syscall.StartupInfo{Desktop: wide(st + "\\QuietClipPrivate")}
	si.Cb = uint32(unsafe.Sizeof(si))
	var pi syscall.ProcessInformation
	if err = syscall.CreateProcess(wide(exe), nil, nil, nil, false, 0, nil, wide(filepath.Dir(exe)), &si, &pi); err != nil {
		t.Fatal(err)
	}
	defer syscall.CloseHandle(pi.Thread)
	defer syscall.CloseHandle(pi.Process)
	var w uintptr
	for i := 0; i < 65; i++ {
		time.Sleep(50 * time.Millisecond)
		w = ui("FindWindowW", ptr(appClass), ptr(title))
		if w != 0 && ui("GetWindowLongW", w, 0xfffffff0)&0x10000000 != 0 && ui("GetDlgItem", w, uintptr(primaryID)) != 0 {
			break
		}
	}
	var id uint32
	ui("GetWindowThreadProcessId", w, ptr(&id))
	if w == 0 || id != pi.ProcessId {
		t.Fatalf("no matching first-run window, id: %d", id)
	}
	defer func() {
		ui("PostMessageW", w, 16, 0, 0)
		if r, _ := syscall.WaitForSingleObject(pi.Process, 4000); r != 0 {
			t.Error("did not exit")
		}
	}()
	for i, expect := range []string{"Уже разрешено", "Настроить сеть"} {
		b := ui("GetDlgItem", w, uintptr(secondaryID+i))
		var label [80]uint16
		length := ui("SendMessageW", b, 13, 80, ptr(&label[0]))
		desktop := ui("GetDesktopWindow")
		style := func(win uintptr) uintptr { return ui("GetWindowLongW", win, 0xfffffff0) }
		t.Logf("window %x desktop %x button %x visible %d title %s", style(w), style(desktop), style(b), ui("IsWindowVisible", b), syscall.UTF16ToString(label[:]))
		// IsWindowVisible checks ancestors as well. A private window station
		// has a hidden desktop, so check each control's own WS_VISIBLE bit.
		if b == 0 || style(w)&0x10000000 == 0 || style(b)&0x10000000 == 0 || (style(desktop)&0x10000000 != 0 && ui("IsWindowVisible", b) == 0) || length == 0 || syscall.UTF16ToString(label[:]) != expect {
			t.Fatalf("button %d: %s", i, syscall.UTF16ToString(label[:]))
		}
	}
	preview(t, w)
	key, err := os.ReadFile(filepath.Join(dir, "QuietClip", "pair.key"))
	if err != nil || len(key) != 32 {
		t.Fatal("recipient key not generated")
	}
	t.Log("Unpacked app opened the Russian welcome screen and created a new local key")
}

func TestRememberSetup(t *testing.T) {
	dir := t.TempDir()
	setupLocation(dir, "C:\\Example\\QuietClip.exe")
	defer func() { setupDir = ""; setupID = "" }()
	if savedPage() != welcome {
		t.Fatal("not first launch")
	}
	remember(connectPhone)
	if savedPage() != connectPhone {
		t.Fatal("resume")
	}
	remember(ready)
	if savedPage() != ready {
		t.Fatal("done")
	}
	remember(welcome)
	if savedPage() != welcome {
		t.Fatal("reset")
	}
}
