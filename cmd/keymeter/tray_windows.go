package main

import (
	"math"
	"strings"
	"syscall"
	"time"
	"unsafe"
)

const (
	wmTray       = 0x8004
	trayOverlay  = 1
	trayPause    = 2
	trayExit     = 3
	traySettings = 4
	trayExport   = 5
	trayImport   = 6
)

type notifyIconData struct {
	size                uint32
	window              uintptr
	id, flags, callback uint32
	icon                uintptr
	tip                 [128]uint16
	state, stateMask    uint32
	info                [256]uint16
	version             uint32
	infoTitle           [64]uint16
	infoFlags           uint32
	guid                [16]byte
	balloonIcon         uintptr
}

type trayIcon struct {
	data           notifyIconData
	taskbarCreated uintptr
	registered     bool
	nextUpdate     time.Time
}

var notifyIcon = syscall.NewLazyDLL("shell32.dll").NewProc("Shell_NotifyIconW")

func newTray(window uintptr) (trayIcon, error) {
	restart, err := checked(user.NewProc("RegisterWindowMessageW"), uintptr(unsafe.Pointer(wide("TaskbarCreated"))))
	if err != nil {
		return trayIcon{}, err
	}
	instance, err := checked(kernel.NewProc("GetModuleHandleW"), 0)
	if err != nil {
		return trayIcon{}, err
	}
	width, _, _ := user.NewProc("GetSystemMetrics").Call(49)
	height, _, _ := user.NewProc("GetSystemMetrics").Call(50)
	icon, err := checked(user.NewProc("LoadImageW"), instance, 101, 1, width, height, 0x8000)
	if err != nil {
		return trayIcon{}, err
	}
	return trayIcon{
		data: notifyIconData{size: uint32(unsafe.Sizeof(notifyIconData{})), window: window, id: 1,
			flags: 0x87, callback: wmTray, icon: icon, version: 4}, // MESSAGE | ICON | TIP | SHOWTIP
		taskbarCreated: restart,
	}, nil
}

func (t *trayIcon) notify(operation uintptr) bool {
	result, _, _ := notifyIcon.Call(operation, uintptr(unsafe.Pointer(&t.data)))
	return result != 0
}

func (t *trayIcon) update(now time.Time, tip string) {
	if now.Before(t.nextUpdate) {
		return
	}
	t.nextUpdate = now.Add(time.Second)
	text, _ := syscall.UTF16FromString(tip)
	var value [128]uint16
	copy(value[:127], text)
	if t.registered && t.data.tip == value {
		return
	}
	t.data.tip = value
	if t.registered {
		t.registered = t.notify(1) // NIM_MODIFY
		return
	}
	// TaskbarCreated can also be sent for DPI changes while the icon still exists.
	if t.notify(0) || t.notify(1) { // NIM_ADD or NIM_MODIFY
		t.registered = t.notify(4) // NIM_SETVERSION
	}
}

func (a *app) trayTip() string {
	state := "Counting (Hook)"
	switch {
	case a.paused:
		state = "Paused"
	case a.total == math.MaxUint64:
		state = "Counter limit reached"
	case !a.router.useHook:
		state = "Counting (Raw Input fallback)"
	}
	if a.overlayHidden {
		state += " | Overlay hidden"
	}
	return "KeyMeter: " + formatCount(a.total) + "\n" + state
}

func (a *app) trayMenu(pos point) (uintptr, error) {
	menu, err := checked(user.NewProc("CreatePopupMenu"))
	if err != nil {
		return 0, err
	}
	defer user.NewProc("DestroyMenu").Call(menu)
	appendMenu := user.NewProc("AppendMenuW")
	header := strings.ReplaceAll(a.trayTip(), "\n", " | ")
	if _, err := checked(appendMenu, menu, 3, 0, uintptr(unsafe.Pointer(wide(header)))); err != nil {
		return 0, err
	}
	if _, err := checked(appendMenu, menu, 0x800, 0, 0); err != nil {
		return 0, err
	}
	visibility, counting := "Hide overlay", "Pause counting"
	if a.overlayHidden {
		visibility = "Show overlay"
	}
	if a.paused {
		counting = "Resume counting"
	}
	for _, item := range []struct {
		id    uintptr
		label string
	}{{traySettings, "Settings…"}, {trayOverlay, visibility}, {trayPause, counting},
		{trayExport, "Export backup…"}, {trayImport, "Import backup…"}, {trayExit, "Exit KeyMeter"}} {
		if _, err := checked(appendMenu, menu, 0, item.id, uintptr(unsafe.Pointer(wide(item.label)))); err != nil {
			return 0, err
		}
	}
	user.NewProc("SetForegroundWindow").Call(a.window)
	command, _, _ := user.NewProc("TrackPopupMenu").Call(menu, 0x182, uintptr(pos.x), uintptr(pos.y), 0, a.window, 0)
	user.NewProc("PostMessageW").Call(a.window, 0, 0, 0) // WM_NULL dismisses the next popup correctly.
	a.tray.notify(3)                                     // NIM_SETFOCUS
	return command, nil
}

func (a *app) trayCommand(command uintptr) {
	switch command {
	case traySettings:
		if a.backupBusy || a.store.restorePending.Load() {
			return
		}
		if err := a.showSettings(); err != nil {
			notice(a.window, err.Error(), 0x30)
		}
	case trayOverlay:
		a.overlayHidden = !a.overlayHidden
		show := uintptr(4) // SW_SHOWNOACTIVATE
		if a.overlayHidden && a.settings == nil {
			show = 0
		}
		user.NewProc("ShowWindow").Call(a.window, show)
	case trayPause:
		a.pauseRequested = !a.paused
		a.refreshInput(time.Now())
	case trayExport, trayImport:
		a.manageBackup(command == trayExport)
	case trayExit:
		a.exit(a.window)
		return
	}
	a.dirty = true
	a.tray.nextUpdate = time.Time{}
	a.tray.update(time.Now(), a.trayTip())
}
