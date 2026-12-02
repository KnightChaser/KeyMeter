package main

import (
	"strconv"
	"strings"
	"unsafe"
)

type bitmapInfo struct {
	size                       uint32
	width, height              int32
	planes, bits               uint16
	compression, imageSize     uint32
	xPixels, yPixels           int32
	colors, important, palette uint32
}

func formatCount(total uint64) string {
	digits := strconv.FormatUint(total, 10)
	var formatted strings.Builder
	for i := range digits {
		if i > 0 && (len(digits)-i)%3 == 0 {
			formatted.WriteByte(',')
		}
		formatted.WriteByte(digits[i])
	}
	return formatted.String()
}

func render(window uintptr, text string) error {
	var area rect
	if _, err := checked(user.NewProc("SystemParametersInfoW"), 0x30, 0, uintptr(unsafe.Pointer(&area)), 0); err != nil {
		return err
	}
	dpi, err := checked(user.NewProc("GetDpiForSystem"))
	if err != nil {
		return err
	}
	padding, margin := int32((8*dpi+48)/96), int32((16*dpi+48)/96)
	fontHeight := -int32((24*dpi + 36) / 72)

	dc, err := checked(gdi.NewProc("CreateCompatibleDC"), 0)
	if err != nil {
		return err
	}
	defer gdi.NewProc("DeleteDC").Call(dc)
	font, err := checked(gdi.NewProc("CreateFontW"), uintptr(fontHeight), 0, 0, 0,
		600, 0, 0, 0, 1, 0, 0, 4, 0, uintptr(unsafe.Pointer(wide("Segoe UI"))))
	if err != nil {
		return err
	}
	deleteObject := gdi.NewProc("DeleteObject")
	selectObject := gdi.NewProc("SelectObject")
	defer deleteObject.Call(font)
	oldFont, err := checked(selectObject, dc, font)
	if err != nil {
		return err
	}
	defer selectObject.Call(dc, oldFont)

	chars := wide(text)
	const dtRight, dtNoPrefix, dtCalcRect = 0x0002, 0x0800, 0x0400
	drawText := user.NewProc("DrawTextW")
	var extent rect
	if _, err := checked(drawText, dc, uintptr(unsafe.Pointer(chars)), uintptr(len(text)), uintptr(unsafe.Pointer(&extent)), dtCalcRect|dtNoPrefix); err != nil {
		return err
	}
	size := point{extent.right + 2*padding, extent.bottom + 2*padding}
	info := bitmapInfo{size: 40, width: size.x, height: -size.y, planes: 1, bits: 32}
	var bits unsafe.Pointer
	bitmap, err := checked(gdi.NewProc("CreateDIBSection"), dc, uintptr(unsafe.Pointer(&info)), 0, uintptr(unsafe.Pointer(&bits)), 0, 0)
	if err != nil {
		return err
	}
	defer deleteObject.Call(bitmap)
	oldBitmap, err := checked(selectObject, dc, bitmap)
	if err != nil {
		return err
	}
	defer selectObject.Call(dc, oldBitmap)

	pixels := unsafe.Slice((*uint32)(bits), int(size.x)*int(size.y))
	clear(pixels)
	gdi.NewProc("SetTextColor").Call(dc, 0xFFFFFF)
	gdi.NewProc("SetBkMode").Call(dc, 1)
	textArea := rect{padding, padding, size.x - padding, size.y - padding}
	if _, err := checked(drawText, dc, uintptr(unsafe.Pointer(chars)), uintptr(len(text)), uintptr(unsafe.Pointer(&textArea)), dtRight|dtNoPrefix); err != nil {
		return err
	}
	if _, err := checked(gdi.NewProc("GdiFlush")); err != nil {
		return err
	}
	for i, pixel := range pixels {
		// The grayscale mask becomes premultiplied white BGRA.
		pixels[i] = (pixel & 0xFF) * 0x01010101
	}
	pos := point{area.right - size.x - margin, area.bottom - size.y - margin}
	origin := point{}
	blend := [4]byte{0, 0, 255, 1}
	_, err = checked(user.NewProc("UpdateLayeredWindow"), window, 0, uintptr(unsafe.Pointer(&pos)), uintptr(unsafe.Pointer(&size)), dc,
		uintptr(unsafe.Pointer(&origin)), 0, uintptr(unsafe.Pointer(&blend)), 2)
	return err
}
