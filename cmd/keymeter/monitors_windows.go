package main

import (
	"errors"
	"syscall"
	"unsafe"
)

type monitor struct {
	handle  uintptr
	device  string
	work    rect
	primary bool
}

type monitorInfo struct {
	size         uint32
	bounds, work rect
	flags        uint32
	device       [32]uint16
}

var collectMonitor = syscall.NewCallback(func(handle, _ uintptr, _ unsafe.Pointer, data unsafe.Pointer) uintptr {
	info := monitorInfo{size: uint32(unsafe.Sizeof(monitorInfo{}))}
	if result, _, _ := user.NewProc("GetMonitorInfoW").Call(handle, uintptr(unsafe.Pointer(&info))); result != 0 {
		list := (*[]monitor)(data)
		*list = append(*list, monitor{handle, syscall.UTF16ToString(info.device[:]), info.work, info.flags&1 != 0})
	}
	return 1
})

func monitors() ([]monitor, error) {
	var list []monitor
	if _, err := checked(user.NewProc("EnumDisplayMonitors"), 0, 0, collectMonitor, uintptr(unsafe.Pointer(&list))); err != nil {
		return nil, err
	}
	if len(list) == 0 {
		return nil, errors.New("no active monitor")
	}
	return list, nil
}

func pickMonitor(list []monitor, device string) monitor {
	selected := list[0]
	for _, m := range list {
		if m.device == device {
			return m
		}
		if m.primary {
			selected = m
		}
	}
	return selected
}

var getMonitorDPI = syscall.NewLazyDLL("shcore.dll").NewProc("GetDpiForMonitor")

func (m monitor) dpi() uintptr {
	var x, y uint32
	hr, _, _ := getMonitorDPI.Call(m.handle, 0, uintptr(unsafe.Pointer(&x)), uintptr(unsafe.Pointer(&y)))
	if hr == 0 && x != 0 {
		return uintptr(x)
	}
	dpi, _, _ := user.NewProc("GetDpiForSystem").Call()
	return max(96, dpi)
}

func scaleDIP(value int, dpi uintptr) int32 { return int32((uintptr(value)*dpi + 48) / 96) }

func overlayPosition(area rect, size point, p preferences, dpi uintptr) point {
	mx, my := scaleDIP(p.MarginX, dpi), scaleDIP(p.MarginY, dpi)
	x, y := area.right-size.x-mx, area.bottom-size.y-my
	if p.Anchor&1 != 0 {
		x = area.left + mx
	}
	if p.Anchor&2 != 0 {
		y = area.top + my
	}
	return point{max(area.left, min(x, area.right-size.x)), max(area.top, min(y, area.bottom-size.y))}
}
