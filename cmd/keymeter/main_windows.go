package main

import (
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"syscall"
	"unsafe"
)

const (
	wmDestroy           = 0x0002
	wmClose             = 0x0010
	wmEndSession        = 0x0016
	wmSettingChange     = 0x001A
	wmDisplayChange     = 0x007E
	wmInputDeviceChange = 0x00FE
	wmInput             = 0x00FF
	wmTimer             = 0x0113
	wmPowerBroadcast    = 0x0218
	wmSessionChange     = 0x02B1
	wmDPIChanged        = 0x02E0
	className           = "KeyMeter.Overlay"
)

type point struct{ x, y int32 }
type rect struct{ left, top, right, bottom int32 }

type windowClass struct {
	style                         uint32
	callback                      uintptr
	classExtra, windowExtra       int32
	instance, icon, cursor, brush uintptr
	menu, name                    *uint16
}

type message struct {
	window         uintptr
	id             uint32
	wparam, lparam uintptr
	time           uint32
	pos            point
	private        uint32
}

type rawDevice struct {
	page, usage uint16
	flags       uint32
	window      uintptr
}

type rawKeyboard struct {
	kind, size                        uint32
	device, inputCode                 uintptr
	scan, flags, reserved, virtualKey uint16
	message, extra                    uint32
	_                                 [8]byte // RAWINPUT's union also has a 24-byte mouse variant.
}

type app struct {
	window                              uintptr
	count                               counter
	store                               *store
	dirty, saveFailed, closing          bool
	sessionRegistered                   bool
	failure                             error
	diagnostics                         bool
	rawPresses, countedPresses          uint64
	rawMessages, readErrors, invalidRaw uint64
	hook                                *diagnosticHook
	hookPresses                         uint64
}

var defWindowProc = user.NewProc("DefWindowProcW")
var readRawInput = user.NewProc("GetRawInputData")
var wts = syscall.NewLazyDLL("wtsapi32.dll")

func (a *app) raw(lparam uintptr) {
	if a.diagnostics {
		a.rawMessages++
		a.dirty = true
	}
	var input rawKeyboard
	size := uint32(unsafe.Sizeof(input))
	n, _, _ := readRawInput.Call(lparam, 0x10000003, uintptr(unsafe.Pointer(&input)), uintptr(unsafe.Pointer(&size)), unsafe.Offsetof(input.scan))
	a.handleRawResult(n, input)
}

func (a *app) handleRawResult(n uintptr, input rawKeyboard) {
	if uint32(n) == ^uint32(0) {
		if a.diagnostics {
			a.readErrors++
		}
		return
	}
	const keyboardBytes = unsafe.Offsetof(input.extra) + unsafe.Sizeof(input.extra)
	if n < keyboardBytes || n > unsafe.Sizeof(input) || input.kind != 1 {
		if a.diagnostics {
			a.invalidRaw++
		}
		return
	}
	a.handleKeyboard(input)
}

func (a *app) handleKeyboard(input rawKeyboard) {
	released := input.flags&1 != 0
	if a.diagnostics && !released {
		a.rawPresses++
		a.dirty = true
	}
	if input.scan == 0xFF || input.virtualKey == 0xFF {
		return
	}
	k := key{device: input.device, scan: input.scan, prefix: input.flags & 6}
	if k.scan == 0 {
		k.fallback = input.virtualKey
		if k.fallback == 0 {
			return
		}
	}
	if a.count.input(k, released) {
		if a.diagnostics {
			a.countedPresses++
		}
		a.store.desired.Store(a.count.total)
		a.dirty = true
		// The legacy Pause sequence has no corresponding break event.
		if input.virtualKey == 0x13 && k.prefix == 4 {
			delete(a.count.down, k)
		}
	}
}

func (a *app) overlayText() string {
	if a.diagnostics {
		return "WM_INPUT " + formatCount(a.rawMessages) + "  |  Read errors " + formatCount(a.readErrors) +
			"  |  Format " + formatCount(a.invalidRaw) + "\nRaw " + formatCount(a.rawPresses) +
			"  |  Hook " + formatCount(a.hookPresses) + "  |  Counted " + formatCount(a.countedPresses)
	}
	return formatCount(a.count.total)
}

func (a *app) windowProc(window, msg, wparam, lparam uintptr) uintptr {
	switch msg {
	case wmInput:
		if !a.closing {
			a.raw(lparam)
		}
		// Windows releases foreground Raw Input resources in DefWindowProcW.
	case wmInputDeviceChange:
		if wparam == 2 {
			a.count.removeDevice(lparam)
		}
	case wmSessionChange:
		if wparam == 7 || wparam == 8 {
			clear(a.count.down)
		}
	case wmPowerBroadcast:
		if wparam == 4 || wparam == 18 {
			clear(a.count.down)
		}
	case wmDisplayChange, wmSettingChange, wmDPIChanged:
		a.dirty = true
	case wmTimer:
		if a.closing {
			return 0
		}
		if a.hook != nil {
			if presses := a.hook.presses.Load(); presses != a.hookPresses {
				a.hookPresses = presses
				a.dirty = true
			}
		}
		if a.dirty {
			a.dirty = false
			if err := render(window, a.overlayText()); err != nil {
				a.failure = err
				a.exit(window)
				return 0
			}
			if a.count.total == math.MaxUint64 {
				notice(window, "The counter has reached its maximum value.", 0x30)
			}
		}
		select {
		case err := <-a.store.result:
			report := err != nil && !a.saveFailed
			a.saveFailed = err != nil
			if report {
				notice(window, "Saving failed. KeyMeter will retry.\n\n"+err.Error(), 0x30)
			}
		default:
		}
		return 0
	case wmEndSession:
		if wparam != 0 {
			a.exit(window)
		}
		return 0
	case wmClose:
		a.exit(window)
		return 0
	case wmDestroy:
		if a.sessionRegistered {
			wts.NewProc("WTSUnRegisterSessionNotification").Call(window)
		}
		user.NewProc("PostQuitMessage").Call(0)
		return 0
	}
	result, _, _ := defWindowProc.Call(window, msg, wparam, lparam)
	return result
}

func (a *app) exit(window uintptr) {
	a.closing = true
	if _, err := checked(user.NewProc("DestroyWindow"), window); err != nil {
		a.failure = errors.Join(a.failure, err)
		user.NewProc("PostQuitMessage").Call(1)
	}
}

func notice(window uintptr, message string, icon uintptr) {
	user.NewProc("MessageBoxW").Call(window, uintptr(unsafe.Pointer(wide(message))), uintptr(unsafe.Pointer(wide("KeyMeter"))), icon)
}

func run(diagnostics bool) (err error) {
	local := os.Getenv("LOCALAPPDATA")
	if !filepath.IsAbs(local) {
		return errors.New("LOCALAPPDATA must be an absolute path")
	}
	if _, err := checked(user.NewProc("SetProcessDpiAwarenessContext"), ^uintptr(3)); err != nil {
		return err
	}
	s, err := openStore(filepath.Join(local, "KeyMeter"))
	if err != nil {
		return err
	}
	recovered := s.repair
	a := app{store: s, count: counter{total: s.last, down: make(map[key]struct{})}, diagnostics: diagnostics}
	go s.run()
	defer func() { err = errors.Join(err, s.close()) }()

	instance, err := checked(kernel.NewProc("GetModuleHandleW"), 0)
	if err != nil {
		return err
	}
	wc := windowClass{callback: syscall.NewCallback(a.windowProc), instance: instance, name: wide(className)}
	if _, err := checked(user.NewProc("RegisterClassW"), uintptr(unsafe.Pointer(&wc))); err != nil {
		return err
	}
	const exStyle = 0x08000000 | 0x00080000 | 0x00000080 | 0x00000020 | 0x00000008
	a.window, err = checked(user.NewProc("CreateWindowExW"), exStyle, uintptr(unsafe.Pointer(wc.name)), uintptr(unsafe.Pointer(wide("KeyMeter"))),
		0x80000000, 0, 0, 1, 1, 0, 0, instance, 0)
	if err != nil {
		return err
	}
	defer func() {
		if !a.closing {
			a.exit(a.window)
		}
	}()

	if _, err := checked(wts.NewProc("WTSRegisterSessionNotification"), a.window, 0); err != nil {
		return err
	}
	a.sessionRegistered = true
	device := rawDevice{page: 1, usage: 6, flags: 0x100 | 0x2000, window: a.window}
	if _, err := checked(user.NewProc("RegisterRawInputDevices"), uintptr(unsafe.Pointer(&device)), 1, unsafe.Sizeof(device)); err != nil {
		return err
	}
	if diagnostics {
		hook, hookErr := startDiagnosticHook()
		if hookErr != nil {
			return fmt.Errorf("start diagnostic keyboard hook: %w", hookErr)
		}
		a.hook = hook
		defer func() { err = errors.Join(err, hook.close()) }()
	}
	if err := render(a.window, a.overlayText()); err != nil {
		return err
	}
	if _, err := checked(user.NewProc("SetTimer"), a.window, 1, 80, 0); err != nil {
		return err
	}
	user.NewProc("ShowWindow").Call(a.window, 4)
	if recovered {
		notice(a.window, "The previous count was recovered from the backup.", 0x30)
	}
	if a.count.total == math.MaxUint64 {
		notice(a.window, "The counter has reached its maximum value.", 0x30)
	}
	getMessage := user.NewProc("GetMessageW")
	translate := user.NewProc("TranslateMessage")
	dispatch := user.NewProc("DispatchMessageW")
	var msg message
	for {
		n, _, callErr := getMessage.Call(uintptr(unsafe.Pointer(&msg)), 0, 0, 0)
		switch int32(n) {
		case -1:
			return fmt.Errorf("GetMessageW failed: %v", callErr)
		case 0:
			return a.failure
		}
		translate.Call(uintptr(unsafe.Pointer(&msg)))
		dispatch.Call(uintptr(unsafe.Pointer(&msg)))
	}
}

func main() {
	runtime.LockOSThread()
	if len(os.Args) == 2 && os.Args[1] == "--quit" {
		window, _, _ := user.NewProc("FindWindowW").Call(uintptr(unsafe.Pointer(wide(className))), 0)
		if window != 0 {
			if _, err := checked(user.NewProc("PostMessageW"), window, wmClose, 0, 0); err != nil {
				notice(0, err.Error(), 0x10)
				os.Exit(1)
			}
		}
		return
	}
	diagnostics := len(os.Args) == 2 && os.Args[1] == "--diagnostics"
	if len(os.Args) != 1 && !diagnostics {
		notice(0, "Usage: KeyMeter.exe [--diagnostics | --quit]", 0x30)
		os.Exit(2)
	}
	if err := run(diagnostics); err != nil {
		notice(0, err.Error(), 0x10)
		os.Exit(1)
	}
}
