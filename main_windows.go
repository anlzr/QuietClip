package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"syscall"
	"time"
	"unsafe"
)

var gdi = syscall.NewLazyDLL("gdi32.dll")
var shell = syscall.NewLazyDLL("shell32.dll")

type rect struct{ left, top, right, bottom int32 }
type wc struct {
	size, style                        uint32
	proc                               uintptr
	classExtra, windowExtra            int32
	instance, icon, cursor, background uintptr
	menu, name                         *uint16
	smallIcon                          uintptr
}
type message struct {
	window  uintptr
	id      uint32
	w, l    uintptr
	ms      uint32
	x, y    int32
	private uint32
}
type paintStruct struct {
	dc              uintptr
	erase           int32
	area            rect
	restore, update int32
	reserved        [32]byte
}
type trayIcon struct {
	size                uint32
	window              uintptr
	id, flags, callback uint32
	icon                uintptr
	tip                 [128]uint16
	state, stateMask    uint32
	info                [256]uint16
	version             uint32
	title               [64]uint16
	infoFlags           uint32
	guid                [16]byte
	balloon             uintptr
}

var notify trayIcon
var fonts [4]uintptr
var host, status, network, shownPin string
var pairControl = &pairing{}

type update struct{ kind, detail string }

var changes = make(chan update, 16)

const changedMsg = 0x8003

var pending = make(chan string, 1)
var appClass = wide("QuietClip.Local.v1")
var title = wide("QuietClip")

const pasteMsg = 0x8001
const trayMsg = 0x8002

func rgb(c uintptr) uintptr   { return (c&255)<<16 | c&0xff00 | (c>>16)&255 }
func brush(c uintptr) uintptr { return call(gdi, "CreateSolidBrush", rgb(c)) }
func fill(dc, b uintptr, x, y, w, h int32) {
	r := &rect{x, y, x + w, y + h}
	ui("FillRect", dc, ptr(r), b)
	runtime.KeepAlive(r)
}
func draw(dc uintptr, font int, x, y, w, h int32, c uintptr, s string) {
	prev := call(gdi, "SelectObject", dc, fonts[font])
	call(gdi, "SetTextColor", dc, rgb(c))
	txt := wide(s)
	r := &rect{x, y, x + w, y + h}
	ui("DrawTextW", dc, ptr(txt), 0xffffffff, ptr(r), 0x810)
	runtime.KeepAlive(r)
	runtime.KeepAlive(txt)
	call(gdi, "SelectObject", dc, prev)
}
func paint(hwnd uintptr) {
	var ps paintStruct
	dc := ui("BeginPaint", hwnd, ptr(&ps))
	defer ui("EndPaint", hwnd, ptr(&ps))
	paintContent(dc)
	runtime.KeepAlive(&ps)
}
func paintContent(dc uintptr) {
	call(gdi, "SetBkMode", dc, 1)
	redrawSetup(dc)
	draw(dc, 3, 28, 443, 618, 25, 0x485c75, "Без шифрования. Используй в доверенной сети и не отправляй пароли или коды.")
}
func show(hwnd uintptr) {
	if ui("IsIconic", hwnd) != 0 {
		ui("ShowWindow", hwnd, 9)
	}
	ui("ShowWindow", hwnd, 5)
	ui("SetForegroundWindow", hwnd)
}
func windowProc(hwnd, msg, w, l uintptr) uintptr {
	switch msg {
	case 0x113, changedMsg:
		refresh := false
		select {
		case ok := <-opening:
			networkDone(hwnd, ok)
			refresh = true
		default:
		}
		for len(changes) > 0 {
			networkReport(hwnd, <-changes)
			refresh = true
		}
		if current := pairControl.code(); current != shownPin {
			shownPin = current
			refresh = true
		}
		if refresh {
			ui("InvalidateRect", hwnd, 0, 1)
		}
		return 0
	case 0x0f:
		paint(hwnd)
		return 0
	case 0x0318: // WM_PRINTCLIENT for window previews
		paintContent(w)
		return 0
	case 0x111:
		button(hwnd, w&65535)
		return 0
	case 16:
		if working {
			return 0
		}
		ui("DestroyWindow", hwnd)
		return 0
	case trayMsg:
		if l == 0x202 || l == 0x205 {
			show(hwnd)
		}
		return 0
	case pasteMsg:
		select {
		case s := <-pending:
			if putClip(hwnd, s) {
				status = "Готово к вставке    ·    " + time.Now().Format("15:04:05")
				ui("InvalidateRect", hwnd, 0, 1)
				return 1
			}
			status = "Буфер занят. Повтори отправку."
			ui("InvalidateRect", hwnd, 0, 1)
		default:
		}
		return 0
	case 2:
		call(shell, "Shell_NotifyIconW", 2, ptr(&notify))
		ui("PostQuitMessage", 0)
		return 0
	}
	return ui("DefWindowProcW", hwnd, msg, w, l)
}
func createWindow() uintptr {
	inst := call(kernel, "GetModuleHandleW", 0)
	icon := ui("LoadIconW", 0, 32512)
	class := wc{proc: syscall.NewCallback(windowProc), instance: inst, icon: icon, cursor: ui("LoadCursorW", 0, 32512), background: call(gdi, "GetStockObject", 0), name: appClass}
	class.size = uint32(unsafe.Sizeof(class))
	if ui("RegisterClassExW", ptr(&class)) == 0 {
		return 0
	}
	face := wide("Segoe UI")
	for i, size := range []int32{17, 30, 18, 14} {
		weight := uintptr(400)
		if i == 1 || i == 2 {
			weight = 600
		}
		fonts[i] = call(gdi, "CreateFontW", uintptr(-size), 0, 0, 0, weight, 0, 0, 0, 1, 0, 0, 5, 0, ptr(face))
	}
	runtime.KeepAlive(face)
	const style = 0x10ca0000
	r := rect{0, 0, 654, 477}
	ui("AdjustWindowRect", ptr(&r), style, 0)
	width, height := uintptr(r.right-r.left), uintptr(r.bottom-r.top)
	x, y := (ui("GetSystemMetrics", 0)-width)/2, (ui("GetSystemMetrics", 1)-height)/2
	hwnd := ui("CreateWindowExW", 0, ptr(appClass), ptr(title), style, x, y, width, height, 0, 0, inst, 0)
	if hwnd == 0 {
		return 0
	}
	makeButtons(hwnd, inst)
	notify = trayIcon{window: hwnd, id: 1, flags: 7, callback: trayMsg, icon: icon}
	notify.size = uint32(unsafe.Sizeof(notify))
	copy(notify.tip[:], syscall.StringToUTF16("QuietClip · Буфер с iPhone"))
	call(shell, "Shell_NotifyIconW", 0, ptr(&notify))
	return hwnd
}
func run() error {
	if old := ui("FindWindowW", ptr(appClass), ptr(title)); old != 0 {
		show(old)
		return nil
	}
	dir := os.Getenv("LOCALAPPDATA")
	if dir == "" {
		return fmt.Errorf("Не найдена папка данных пользователя")
	}
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	setupLocation(filepath.Join(dir, "QuietClip"), exe)
	_, keyErr := os.Stat(filepath.Join(setupDir, "pair.key"))
	key, err := loadKey(setupDir)
	if err != nil {
		return err
	}
	host = localName(key) + ":" + port
	shownPin = pairControl.code()
	status = "Жду подключения iPhone"
	network = "Проверяю сеть…"
	page = savedPage()
	if os.IsNotExist(keyErr) && page == ready {
		page = connectPhone
		remember(connectPhone)
	}
	if page == welcome && keyErr == nil && os.Getenv("QUIETCLIP_RECONNECT") == "1" {
		resuming = true
	}
	if page == ready && os.Getenv("QUIETCLIP_UPDATED") == "1" {
		status = "QuietClip обновлён. Подключение iPhone сохранено."
	}
	configured = page == ready
	hwnd := createWindow()
	if hwnd == 0 {
		return fmt.Errorf("Не удалось создать окно QuietClip")
	}
	post := func(kind, s string) {
		select {
		case changes <- update{kind, s}:
			ui("PostMessageW", hwnd, changedMsg, 0, 0)
		default:
		}
	}
	pairControl.report = func(s string) { post("phone", s) }
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	ui("SetTimer", hwnd, 1, 1000, 0)
	networkStart = func() {
		go watchLAN(ctx, key, pairControl, func(s string) bool {
			pending <- s
			return ui("SendMessageW", hwnd, pasteMsg, 0, 0) == 1
		}, func(s string) { post("network", s) })
	}
	if page != welcome {
		beginReceiving()
	}
	show(hwnd)
	var m message
	for int32(ui("GetMessageW", ptr(&m), 0, 0, 0)) > 0 {
		if ui("IsDialogMessageW", hwnd, ptr(&m)) != 0 {
			continue
		}
		ui("TranslateMessage", ptr(&m))
		ui("DispatchMessageW", ptr(&m))
	}
	return nil
}
func main() {
	runtime.LockOSThread()
	if len(os.Args) == 2 && (os.Args[1] == "--allow-network" || os.Args[1] == "--remove-network") {
		os.Exit(networkHelper(os.Args[1]))
	}
	if err := run(); err != nil {
		s := wide(err.Error())
		ui("MessageBoxW", 0, ptr(s), ptr(title), 16)
		runtime.KeepAlive(s)
	}
}
