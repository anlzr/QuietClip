package main

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

const (
	welcome = iota
	connectPhone
	addShortcut
	tryIt
	ready
)
const (
	backID      = 111
	secondaryID = 112
	primaryID   = 113
)

var page int
var networkStarted, working, configured bool
var resuming bool
var networkStart func()
var setupDir, setupID, notice string
var controls [3]uintptr
var opening = make(chan bool, 1)

func setupLocation(dir, exe string) {
	setupDir = dir
	setupID = installID(exe)
}
func savedPage() int {
	b, _ := os.ReadFile(filepath.Join(setupDir, "setup-"+setupID+".txt"))
	switch string(b) {
	case "connected":
		return connectPhone
	case "done":
		return ready
	}
	return welcome
}
func remember(step int) {
	if setupDir == "" {
		return
	}
	state := "connected"
	if step == ready {
		state = "done"
	}
	file := filepath.Join(setupDir, "setup-"+setupID+".txt")
	if step == welcome {
		os.Remove(file)
		return
	}
	_ = os.WriteFile(file, []byte(state), 0600)
}
func beginReceiving() {
	if networkStarted {
		return
	}
	networkStarted = true
	if networkStart != nil {
		networkStart()
	}
}
func afterPermission(hwnd uintptr) {
	beginReceiving()
	if resuming {
		resuming = false
		goPage(hwnd, ready)
		status = "Адрес сохранён. Проверь отправку с телефона."
		return
	}
	goPage(hwnd, connectPhone)
}
func makeButtons(hwnd, inst uintptr) {
	klass := wide("BUTTON")
	for i := range controls {
		x := []uintptr{26, 210, 424}[i]
		width := []uintptr{172, 202, 204}[i]
		b := ui("CreateWindowExW", 0, ptr(klass), 0, 0x40010000, x, 396, width, 40, hwnd, uintptr(backID+i), inst, 0)
		ui("SendMessageW", b, 0x30, fonts[0], 1)
		controls[i] = b
	}
	runtime.KeepAlive(klass)
	refreshButtons(hwnd)
}
func refreshButtons(hwnd uintptr) {
	labels := [5][3]string{
		{"", "Уже разрешено", "Настроить сеть"},
		{"Назад", "", "Далее"},
		{"Назад", "", "Команда добавлена"},
		{"Назад", "", "Готово"},
		{"Инструкция", "Убрать доступ", "Свернуть в трей"},
	}[page]

	if page == welcome && networkStarted {
		labels = [3]string{"", "Настроить сеть", "К подключению"}
	}
	if working {
		labels = [3]string{"", "", "Подожди…"}
	}
	for i, b := range controls {
		if labels[i] == "" {
			ui("ShowWindow", b, 0)
			continue
		}
		label := wide(labels[i])
		ui("SetWindowTextW", b, ptr(label))
		runtime.KeepAlive(label)
		enabled := uintptr(1)
		if working {
			enabled = 0
		}
		ui("EnableWindow", b, enabled)
		ui("ShowWindow", b, 5)
	}
	ui("InvalidateRect", hwnd, 0, 1)
}
func goPage(hwnd uintptr, to int) {
	notice = ""
	page = to
	if to == ready {
		configured = true
		remember(ready)
	}
	refreshButtons(hwnd)
}
func prompt(hwnd uintptr, s string) bool {
	msg := wide(s)
	defer runtime.KeepAlive(msg)
	return ui("MessageBoxW", hwnd, ptr(msg), ptr(title), 0x124) == 6
}
func button(hwnd, id uintptr) {
	if working {
		return
	}
	if id == primaryID {
		switch page {
		case welcome:
			if networkStarted {
				goPage(hwnd, connectPhone)
				return
			}
			if !prompt(hwnd, "Разрешить QuietClip принимать текст от устройств в той же сети?\n\nWindows попросит права администратора для двух правил брандмауэра. Правила действуют только для этой программы в частных и общедоступных сетях. Их можно убрать в окне QuietClip.") {
				return
			}
			configureWindows(hwnd, false)
		case connectPhone, addShortcut, tryIt:
			goPage(hwnd, page+1)
		case ready:
			if call(shell, "Shell_NotifyIconW", 1, ptr(&notify)) != 0 || call(shell, "Shell_NotifyIconW", 0, ptr(&notify)) != 0 {
				ui("ShowWindow", hwnd, 0)
			} else {
				ui("ShowWindow", hwnd, 6)
			}
		}
	} else if id == secondaryID {
		if page == welcome {
			if networkStarted {
				if prompt(hwnd, "Проверить и при необходимости добавить правила QuietClip для локальной сети? Windows попросит подтверждение администратора.") {
					configureWindows(hwnd, false)
				}
				return
			}
			afterPermission(hwnd)
		} else if page == ready && prompt(hwnd, "Убрать сетевые разрешения этой копии QuietClip и закрыть программу?\n\nWindows попросит подтверждение. Команда на iPhone сохранится.") {
			configureWindows(hwnd, true)
		}
	} else if id == backID {
		if page == ready {
			goPage(hwnd, welcome)
		} else if page > welcome {
			goPage(hwnd, page-1)
		}
	}
}
func configureWindows(hwnd uintptr, remove bool) {
	working = true
	notice = "Жду разрешения Windows…"
	refreshButtons(hwnd)
	go func() { opening <- askWindows(hwnd, remove); ui("PostMessageW", hwnd, changedMsg, 0, 0) }()
}
func networkDone(hwnd uintptr, ok bool) {
	working = false
	if !ok {
		notice = "Windows не дала доступ. Проверь права администратора."
		refreshButtons(hwnd)
		return
	}
	if page == ready {
		remember(welcome)
		ui("PostMessageW", hwnd, 16, 0, 0)
		return
	}
	if !configured {
		remember(connectPhone)
	}
	afterPermission(hwnd)
}
func networkReport(hwnd uintptr, c update) {
	if c.kind == "network" {
		network = c.detail
		return
	}
	status = c.detail + "   ·   " + time.Now().Format("15:04:05")
	if c.detail == "iPhone подключён" && page == connectPhone && !working {
		goPage(hwnd, addShortcut)
	}
}
func redrawSetup(dc uintptr) {
	const ink = 0x152c47
	const muted = 0x425976
	const blue = 0x1559c8
	const green = 0x087056
	pale := brush(0xeff5ff)
	defer call(gdi, "DeleteObject", pale)
	accent := brush(blue)
	defer call(gdi, "DeleteObject", accent)
	fill(dc, pale, 0, 0, 654, 56)
	draw(dc, 2, 26, 15, 230, 30, blue, "QuietClip   1.1")
	stage := []string{"Шаг 1 из 4", "Шаг 2 из 4", "Шаг 3 из 4", "Шаг 4 из 4", "iPhone  →  Windows"}[page]
	draw(dc, 0, 461, 15, 180, 30, muted, stage)
	if page < ready {
		fill(dc, accent, 0, 53, int32(654*(page+1)/4), 3)
	}
	heading := func(s string) { draw(dc, 1, 26, 73, 605, 45, ink, s) }
	line := func(y int32, s string) { draw(dc, 0, 28, y, 596, 61, muted, s) }
	bold := func(y int32, s string) { draw(dc, 2, 28, y, 600, 34, ink, s) }
	pill := func(y int32, s string) { fill(dc, pale, 26, y, 602, 46); draw(dc, 2, 40, y+10, 577, 32, blue, s) }
	switch page {
	case welcome:
		if resuming {
			heading("Восстановим подключение")
			line(125, "На компьютере сохранился адрес твоего iPhone. Повторно добавлять Send Clipboard и назначать двойное касание не нужно.")
			bold(193, "Разреши доступ из новой папки")
			line(226, "Нажми «Настроить сеть» и подтверди запрос Windows. Сетевые разрешения связаны с местом хранения программы.")
			line(292, "Затем отправь текст с iPhone и нажми Ctrl+V в Блокноте. Если адрес ПК сменился, открой «Инструкция» для повторной настройки.")
			break
		}
		heading("Скопируй на iPhone, вставь на ПК")
		line(125, "Скопируй текст или ссылку и дважды коснись спинки iPhone. На компьютере останется нажать Ctrl+V.")
		bold(193, "Подключи устройства к одной сети")
		line(226, "Подойдёт домашний Wi-Fi. ПК можно подключить к тому же роутеру кабелем или к раздаче интернета с iPhone.")
		if networkStarted {
			line(292, "Нажми «К подключению», чтобы увидеть адрес и код. Если телефон не видит ПК, проверь разрешения кнопкой «Настроить сеть».")
		} else {
			line(292, "Нажми «Настроить сеть» и подтверди запрос Windows. «Уже разрешено» выбирай, если доступ на этом ПК уже настроен.")
		}
	case connectPhone:
		heading("Открой Safari на iPhone")
		line(122, "Введи в адресную строку этот адрес целиком, включая http://")
		pill(158, "http://"+host)
		draw(dc, 3, 28, 215, 605, 45, muted, network)
		bold(254, "Введи код на iPhone")
		draw(dc, 0, 28, 289, 342, 58, muted, "Нажми «Подключить». Компьютер сам покажет следующий шаг.")
		fill(dc, pale, 399, 253, 228, 76)
		draw(dc, 1, 453, 269, 165, 44, blue, shownPin[:3]+" "+shownPin[3:])
	case addShortcut:
		heading("Добавь готовую команду")
		bold(127, "На странице в Safari нажми «Скопировать адрес»")
		line(164, "Затем нажми «Добавить Send Clipboard». Откроется приложение «Команды». При необходимости нажми «Настроить».")
		pill(228, "В поле Insert Your Server IP вставь адрес целиком")
		line(291, "Сначала сотри пример в этом поле. Подтверди добавление команды. Если ссылка не открылась, проверь интернет на iPhone.")
	case tryIt:
		heading("Настрой двойное касание")
		line(124, "На iPhone открой «Настройки» → «Универсальный доступ» → «Касание» → «Касание задней панели» → «Двойное касание».")
		pill(187, "Выбери Send Clipboard")
		bold(250, "Проверь в Блокноте")
		line(282, "Скопируй на iPhone слово «Привет» и дважды коснись спинки. Разреши отправку на этот ПК, если появится запрос. В Блокноте нажми Ctrl+V.")
	case ready:
		heading("Буфер с iPhone")
		if strings.HasPrefix(network, "Жду") || strings.HasPrefix(network, "Порт") || strings.HasPrefix(network, "Проверяю") {
			pill(125, network)
		} else {
			pill(125, "Приём включён    ·    "+host)
		}
		line(189, "Скопируй текст или ссылку, дважды коснись спинки iPhone и нажми Ctrl+V на ПК. Вставлять можно в любое текстовое поле.")
		bold(251, "Для работы оставь QuietClip открытым")
		line(285, "«Свернуть в трей» уберёт окно к часам. Нажми значок или запусти QuietClip снова, чтобы вернуться. Крестик остановит приём.")
	}
	msg := status
	color := uintptr(green)
	if page == welcome {
		msg = "Понадобятся iPhone, Windows и интернет для установки команды."
		color = muted
	}
	if notice != "" {
		msg = notice
		color = 0xa14717
	}
	draw(dc, 3, 28, 358, 600, 31, color, msg)
}
