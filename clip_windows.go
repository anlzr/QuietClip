package main

import (
	"runtime"
	"strings"
	"syscall"
	"time"
	"unsafe"
)

var user = syscall.NewLazyDLL("user32.dll")
var kernel = syscall.NewLazyDLL("kernel32.dll")

func call(d *syscall.LazyDLL, name string, args ...uintptr) uintptr {
	ret, _, _ := d.NewProc(name).Call(args...)
	return ret
}
func ui(name string, args ...uintptr) uintptr { return call(user, name, args...) }

// Keep native addresses stable even if a syscall grows this goroutine's stack.
//
//go:uintptrescapes
func stable(p uintptr) uintptr { return p }
func ptr[T any](p *T) uintptr  { return stable(uintptr(unsafe.Pointer(p))) }
func wide(v string) *uint16    { p, _ := syscall.UTF16PtrFromString(v); return p }
func allocate(buf []uint16) uintptr {
	size := uintptr(2 * len(buf))
	h := call(kernel, "GlobalAlloc", 0x42, size)
	if h == 0 {
		return 0
	}
	dest := call(kernel, "GlobalLock", h)
	if dest == 0 {
		call(kernel, "GlobalFree", h)
		return 0
	}
	call(kernel, "RtlMoveMemory", dest, ptr(&buf[0]), size)
	runtime.KeepAlive(buf)
	call(kernel, "GlobalUnlock", h)
	return h
}
func putClip(hwnd uintptr, value string) bool {
	normalized := strings.ReplaceAll(strings.ReplaceAll(value, "\r\n", "\n"), "\n", "\r\n")
	buf, err := syscall.UTF16FromString(normalized)
	if err != nil {
		return false
	}
	h := allocate(buf)
	if h == 0 {
		return false
	}
	defer func() {
		if h != 0 {
			call(kernel, "GlobalFree", h)
		}
	}()
	// Exclude incoming text from Windows clipboard history and cloud sync.
	label := wide("ExcludeClipboardContentFromMonitorProcessing")
	fmtID := ui("RegisterClipboardFormatW", ptr(label))
	runtime.KeepAlive(label)
	if fmtID == 0 {
		return false
	}
	marker := allocate([]uint16{1, 0})
	if marker == 0 {
		return false
	}
	defer func() {
		if marker != 0 {
			call(kernel, "GlobalFree", marker)
		}
	}()
	for i := 0; i < 12; i++ {
		if ui("OpenClipboard", hwnd) != 0 {
			defer ui("CloseClipboard")
			if ui("EmptyClipboard") == 0 || ui("SetClipboardData", fmtID, marker) == 0 {
				return false
			}
			marker = 0
			if ui("SetClipboardData", 13, h) == 0 {
				return false
			}
			h = 0
			return true
		}
		time.Sleep(20 * time.Millisecond)
	}
	return false
}
