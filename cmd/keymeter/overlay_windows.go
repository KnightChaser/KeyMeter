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

func render(window uintptr, text string, p preferences, screen monitor) error {
	area, dpi := screen.work, screen.dpi()
	padding := scaleDIP(p.Padding, dpi)
	fontHeight := -int32((uintptr(p.Size)*dpi + 36) / 72)

	dc, err := checked(gdi.NewProc("CreateCompatibleDC"), 0)
	if err != nil {
		return err
	}
	defer gdi.NewProc("DeleteDC").Call(dc)
	font, err := checked(gdi.NewProc("CreateFontW"), uintptr(fontHeight), 0, 0, 0,
		uintptr(p.Weight), 0, 0, 0, 1, 0, 0, 4, 0, uintptr(unsafe.Pointer(wide(p.Font))))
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

	const dtRight, dtNoPrefix, dtCalcRect = 0x0002, 0x0800, 0x0400
	drawText := user.NewProc("DrawTextW")
	draw := func(value string, area *rect, flags uintptr) error {
		_, err := checked(drawText, dc, uintptr(unsafe.Pointer(wide(value))), ^uintptr(0),
			uintptr(unsafe.Pointer(area)), flags|dtNoPrefix)
		return err
	}
	var extent rect
	if err := draw(text, &extent, dtCalcRect); err != nil {
		return err
	}
	var labelExtent rect
	var labelFont uintptr
	var gap int32
	if p.Label != "" {
		labelHeight := max(1, -fontHeight*55/100)
		labelFont, err = checked(gdi.NewProc("CreateFontW"), uintptr(-labelHeight), 0, 0, 0,
			400, 0, 0, 0, 1, 0, 0, 4, 0, uintptr(unsafe.Pointer(wide(p.Font))))
		if err != nil {
			return err
		}
		defer deleteObject.Call(labelFont)
		selectObject.Call(dc, labelFont)
		err = draw(p.Label, &labelExtent, dtCalcRect|0x20)
		selectObject.Call(dc, font)
		if err != nil {
			return err
		}
		gap = scaleDIP(3, dpi)
	}
	size := point{min(max(extent.right, labelExtent.right)+2*padding, area.right-area.left), min(extent.bottom+labelExtent.bottom+gap+2*padding, area.bottom-area.top)}
	if size.x <= 0 || size.y <= 0 {
		return nil
	}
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
	alignment := uintptr(dtRight)
	if p.Anchor&1 != 0 {
		alignment = 0
	}
	if labelFont != 0 {
		labelArea := rect{textArea.left, textArea.top, textArea.right, min(textArea.bottom, textArea.top+labelExtent.bottom)}
		selectObject.Call(dc, labelFont)
		err := draw(p.Label, &labelArea, alignment|0x8020)
		selectObject.Call(dc, font)
		if err != nil {
			return err
		}
		textArea.top += labelExtent.bottom + gap
	}
	if err := draw(text, &textArea, alignment|0x8000); err != nil {
		return err
	}
	if _, err := checked(gdi.NewProc("GdiFlush")); err != nil {
		return err
	}
	radius := min(scaleDIP(p.Radius, dpi), min(size.x, size.y)/2)
	backgroundAlpha := uint32(0)
	if p.Background {
		backgroundAlpha = uint32((p.BackgroundOpacity*255 + 50) / 100)
	}
	for y := int32(0); y < size.y; y++ {
		for x := int32(0); x < size.x; x++ {
			i := y*size.x + x
			textAlpha := pixels[i] & 0xff
			bg := backgroundAlpha
			dx, dy := radius-min(x, size.x-1-x), radius-min(y, size.y-1-y)
			if dx > 0 && dy > 0 && dx*dx+dy*dy > radius*radius {
				bg = 0
			}
			pixels[i] = overlayPixel(p.TextColor, p.BackgroundColor, textAlpha, bg)
		}
	}
	pos := overlayPosition(area, size, p, dpi)
	origin := point{}
	blend := [4]byte{0, 0, byte((p.Opacity*255 + 50) / 100), 1}
	_, err = checked(user.NewProc("UpdateLayeredWindow"), window, 0, uintptr(unsafe.Pointer(&pos)), uintptr(unsafe.Pointer(&size)), dc,
		uintptr(unsafe.Pointer(&origin)), 0, uintptr(unsafe.Pointer(&blend)), 2)
	return err
}

func overlayPixel(text, background, textAlpha, bgAlpha uint32) uint32 {
	bg := (bgAlpha*(255-textAlpha) + 127) / 255
	result := (textAlpha + bg) << 24
	for shift := uint(0); shift < 24; shift += 8 {
		rgb := ((text>>shift&255)*textAlpha + (background>>shift&255)*bg + 127) / 255
		result |= rgb << shift
	}
	return result
}

func applyOverlayStyle(window uintptr, p preferences) error {
	const exStyle = ^uintptr(19) // GWL_EXSTYLE
	style, _, _ := user.NewProc("GetWindowLongPtrW").Call(window, exStyle)
	transparent := style&0x20 != 0
	if transparent != p.ClickThrough {
		if _, err := checked(user.NewProc("SetWindowLongPtrW"), window, exStyle, style^0x20); err != nil {
			return err
		}
	}
	if (style&0x8 != 0) != p.Topmost {
		order := ^uintptr(1) // HWND_NOTOPMOST
		if p.Topmost {
			order = ^uintptr(0)
		}
		_, err := checked(user.NewProc("SetWindowPos"), window, order, 0, 0, 0, 0, 0x13)
		return err
	}
	return nil
}
