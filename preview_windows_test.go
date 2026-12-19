package main

import (
	"fmt"
	"image"
	"image/png"
	"os"
	"runtime"
	"testing"
)

func preview(t *testing.T, window ...uintptr) {
	if os.Getenv("QUIETCLIP_PREVIEW") != "1" {
		return
	}
	dc := call(gdi, "CreateCompatibleDC", 0)
	defer call(gdi, "DeleteDC", dc)
	bitmap := call(gdi, "CreateBitmap", 654, 477, 1, 32, 0)
	old := call(gdi, "SelectObject", dc, bitmap)
	fill(dc, call(gdi, "GetStockObject", 0), 0, 0, 654, 477)
	if len(window) > 0 {
		if ui("PrintWindow", window[0], dc, 1) == 0 {
			t.Fatal("could not render first-run client area")
		}
	} else {
		w := ui("FindWindowW", ptr(appClass), ptr(title))
		if w == 0 {
			t.Fatal("preview has no window")
		}
		refreshButtons(w)
		ui("SendMessageW", w, 0x318, dc, 4)
		for i, b := range controls {
			if ui("GetWindowLongW", b, 0xfffffff0)&0x10000000 == 0 {
				continue
			}
			call(gdi, "SaveDC", dc)
			call(gdi, "SetViewportOrgEx", dc, []uintptr{26, 210, 424}[i], 396, 0)
			ui("SendMessageW", b, 0x318, dc, 12)
			call(gdi, "RestoreDC", dc, 0xffffffff)
		}
	}
	call(gdi, "SelectObject", dc, old)
	var info = [11]uint32{40, 654, 0xffffffff - 476, 0x200001}
	im := image.NewRGBA(image.Rect(0, 0, 654, 477))
	count := call(gdi, "GetDIBits", dc, bitmap, 0, 477, ptr(&im.Pix[0]), ptr(&info[0]), 0)
	runtime.KeepAlive(&info)
	if count != 477 {
		t.Fatal("preview failed")
	}
	for j := 0; j < len(im.Pix); j += 4 {
		im.Pix[j], im.Pix[j+2], im.Pix[j+3] = im.Pix[j+2], im.Pix[j], 255
	}
	name := fmt.Sprintf(".build/step-%d.png", page)
	if len(window) > 0 {
		name = ".build/extracted-first-run.png"
	}
	f, err := os.Create(name)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err = png.Encode(f, im); err != nil {
		t.Fatal(err)
	}
}
