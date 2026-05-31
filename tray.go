package main

import (
	"syscall"
	"time"
	"unsafe"
)

// Global variables referenced from main.go:
// - nid NOTIFYICONDATAW
// - hTrayIcon uintptr
// - downloadSpeed float64
// - uploadSpeed float64
//
// Constants referenced from main.go:
// - NIM_MODIFY
// - NIF_INFO
// - NIIF_INFO
// - TRANSPARENT
// - DT_LEFT
// - DT_VCENTER
// - DT_SINGLELINE
//
// Structures referenced from main.go:
// - BITMAPINFO
// - BITMAPINFOHEADER
// - ICONINFO
// - RECT
//
// Windows API procedures referenced from main.go:
// - createCompatibleDC
// - deleteDC
// - createDIBSection
// - deleteObject
// - selectObject
// - createSolidBrush
// - fillRect
// - createFontW
// - setBkMode
// - setTextColor
// - drawTextW
// - createIconIndirect
// - destroyIcon
// - shellNotifyIconW
//
// Helper functions referenced from main.go:
// - formatSpeedShort

func createTrayIcon(downSpeed, upSpeed float64) uintptr {
	const iconSize = 16

	// Create device context
	hdc, _, _ := createCompatibleDC.Call(0)
	if hdc == 0 {
		return 0
	}
	defer deleteDC.Call(hdc)

	// Create color bitmap
	var bmi BITMAPINFO
	bmi.BmiHeader.BiSize = uint32(unsafe.Sizeof(bmi.BmiHeader))
	bmi.BmiHeader.BiWidth = iconSize
	bmi.BmiHeader.BiHeight = -iconSize // Top-down
	bmi.BmiHeader.BiPlanes = 1
	bmi.BmiHeader.BiBitCount = 32
	bmi.BmiHeader.BiCompression = 0 // BI_RGB

	var bits unsafe.Pointer
	hBitmap, _, _ := createDIBSection.Call(hdc, uintptr(unsafe.Pointer(&bmi)), 0, uintptr(unsafe.Pointer(&bits)), 0, 0)
	if hBitmap == 0 {
		return 0
	}

	// Create mask bitmap (all zeros = opaque)
	var bmiMask BITMAPINFO
	bmiMask.BmiHeader.BiSize = uint32(unsafe.Sizeof(bmiMask.BmiHeader))
	bmiMask.BmiHeader.BiWidth = iconSize
	bmiMask.BmiHeader.BiHeight = -iconSize
	bmiMask.BmiHeader.BiPlanes = 1
	bmiMask.BmiHeader.BiBitCount = 32
	bmiMask.BmiHeader.BiCompression = 0

	var maskBits unsafe.Pointer
	hMask, _, _ := createDIBSection.Call(hdc, uintptr(unsafe.Pointer(&bmiMask)), 0, uintptr(unsafe.Pointer(&maskBits)), 0, 0)
	if hMask == 0 {
		deleteObject.Call(hBitmap)
		return 0
	}

	oldBmp, _, _ := selectObject.Call(hdc, hBitmap)

	// Fill background (dark)
	bgBrush, _, _ := createSolidBrush.Call(0x1a1a1a)
	rect := RECT{0, 0, iconSize, iconSize}
	fillRect.Call(hdc, uintptr(unsafe.Pointer(&rect)), bgBrush)
	deleteObject.Call(bgBrush)

	// Create larger font for better readability
	font, _, _ := createFontW.Call(
		uintptr(9), 0, 0, 0, 700, 0, 0, 0, 0, 0, 0, 0, 0,
		uintptr(unsafe.Pointer(syscall.StringToUTF16Ptr("Arial"))),
	)
	oldFont, _, _ := selectObject.Call(hdc, font)
	setBkMode.Call(hdc, TRANSPARENT)

	// Draw download speed (green) - top half
	setTextColor.Call(hdc, 0x00cc00)
	downText := formatSpeedShort(downSpeed)
	downRect := RECT{0, -1, 16, 8}
	drawTextW.Call(hdc, uintptr(unsafe.Pointer(syscall.StringToUTF16Ptr(downText))),
		uintptr(len(downText)), uintptr(unsafe.Pointer(&downRect)), DT_LEFT|DT_VCENTER|DT_SINGLELINE)

	// Draw upload speed (orange) - bottom half
	setTextColor.Call(hdc, 0xffb464)
	upText := formatSpeedShort(upSpeed)
	upRect := RECT{0, 7, 16, 16}
	drawTextW.Call(hdc, uintptr(unsafe.Pointer(syscall.StringToUTF16Ptr(upText))),
		uintptr(len(upText)), uintptr(unsafe.Pointer(&upRect)), DT_LEFT|DT_VCENTER|DT_SINGLELINE)

	selectObject.Call(hdc, oldFont)
	deleteObject.Call(font)
	selectObject.Call(hdc, oldBmp)

	// Create icon
	var iconInfo ICONINFO
	iconInfo.FIcon = 1
	iconInfo.HbmMask = hMask
	iconInfo.HbmColor = hBitmap

	hIcon, _, _ := createIconIndirect.Call(uintptr(unsafe.Pointer(&iconInfo)))

	deleteObject.Call(hBitmap)
	deleteObject.Call(hMask)

	return hIcon
}

func updateTrayIcon() {
	newIcon := createTrayIcon(downloadSpeed, uploadSpeed)
	if newIcon != 0 {
		// Destroy old icon if exists
		if hTrayIcon != 0 {
			destroyIcon.Call(hTrayIcon)
		}
		hTrayIcon = newIcon
		nid.HIcon = syscall.Handle(hTrayIcon)
		shellNotifyIconW.Call(NIM_MODIFY, uintptr(unsafe.Pointer(&nid)))
	}
}

func showTrayBalloon(title, message string, timeoutMs int) {
	// Set balloon info
	nid.UFlags |= NIF_INFO
	nid.DwInfoFlags = NIIF_INFO

	// Copy title
	for i := 0; i < 63 && i < len(title); i++ {
		nid.SzInfoTitle[i] = uint16(title[i])
	}
	nid.SzInfoTitle[len(title)] = 0

	// Copy message
	for i := 0; i < 255 && i < len(message); i++ {
		nid.SzInfo[i] = uint16(message[i])
	}
	nid.SzInfo[len(message)] = 0

	shellNotifyIconW.Call(NIM_MODIFY, uintptr(unsafe.Pointer(&nid)))

	// Clear the info flag after showing
	nid.UFlags &^= NIF_INFO

	// Manually dismiss after timeout (Windows ignores app-specified timeout)
	go func() {
		time.Sleep(time.Duration(timeoutMs) * time.Millisecond)
		// Clear balloon by setting empty message
		for i := range nid.SzInfo {
			nid.SzInfo[i] = 0
		}
		for i := range nid.SzInfoTitle {
			nid.SzInfoTitle[i] = 0
		}
		nid.UFlags |= NIF_INFO
		shellNotifyIconW.Call(NIM_MODIFY, uintptr(unsafe.Pointer(&nid)))
		nid.UFlags &^= NIF_INFO
	}()
}
