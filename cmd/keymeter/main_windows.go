package main

import (
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"syscall"
	"time"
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
	window                                uintptr
	rawCounter                            counter
	rawActivity, total, sessionCount      uint64
	backupBusy, importing                 bool
	router                                inputRouter
	store                                 *store
	dirty, saveFailed, closing            bool
	sessionRegistered                     bool
	failure                               error
	diagnostics                           bool
	rawPresses                            uint64
	rawMessages, readErrors, invalidRaw   uint64
	hook                                  *keyboardHook
	hookPresses                           uint64
	tray                                  trayIcon
	applied                               preferences
	preview                               *preferences
	preferencesPath                       string
	settings                              *settingsWindow
	settingsClassRegistered               bool
	screens                               []monitor
	overlayHidden, paused, pauseRequested bool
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
	a.rawActivity++
	if a.rawCounter.input(k, released) {
		// The legacy Pause sequence has no corresponding break event.
		if input.virtualKey == 0x13 && k.prefix == 4 {
			delete(a.rawCounter.down, k)
		}
	}
}

func (a *app) inputSnapshot() (inputSample, bool) {
	s := inputSample{rawTotal: a.rawCounter.total, rawActivity: a.rawActivity, rawHeld: len(a.rawCounter.down)}
	if a.hook == nil {
		return s, true
	}
	var ok bool
	s.hook, ok = a.hook.sample()
	return s, ok
}

func (a *app) addCount(delta uint64) {
	if a.paused || a.importing {
		return
	}
	if delta > math.MaxUint64-a.total {
		delta = math.MaxUint64 - a.total
	}
	if delta != 0 {
		a.total += delta
		a.sessionCount += min(delta, math.MaxUint64-a.sessionCount)
		a.store.desired.Store(a.total)
		a.dirty = true
	}
}

func (a *app) refreshInput(now time.Time) {
	if a.hook != nil && a.diagnostics {
		if presses := a.hook.presses.Load(); presses != a.hookPresses {
			a.hookPresses = presses
			a.dirty = true
		}
	}
	s, ok := a.inputSnapshot()
	if !ok {
		return
	}
	useHook := a.router.useHook
	delta, retry := a.router.update(now, s)
	a.addCount(delta)
	a.paused = a.pauseRequested
	if useHook != a.router.useHook {
		a.dirty = true
	}
	if retry && a.hook != nil {
		a.hook.reinstall()
	}
}

func (a *app) resetHookState() {
	a.router.clearEvidence()
	if a.hook != nil {
		a.hook.reset.Add(1)
	}
}

func (a *app) overlayText() string {
	if a.diagnostics {
		source := "Raw Input"
		if a.router.useHook {
			source = "Hook"
		}
		return "WM_INPUT " + formatCount(a.rawMessages) + "  |  Read errors " + formatCount(a.readErrors) +
			"  |  Format " + formatCount(a.invalidRaw) + "\nRaw " + formatCount(a.rawPresses) +
			"  |  Hook " + formatCount(a.hookPresses) + "  |  Counted " + formatCount(a.sessionCount) +
			"\nSource: " + source
	}
	count := formatCount(a.total)
	if !a.currentPreferences().GroupDigits {
		count = fmt.Sprintf("%d", a.total)
	}
	if !a.router.useHook {
		return count + "\nRaw Input fallback"
	}
	return count
}

func (a *app) currentPreferences() preferences {
	if a.preview != nil {
		return *a.preview
	}
	return a.applied
}

func (a *app) renderOverlay() error {
	p := a.currentPreferences()
	if err := applyOverlayStyle(a.window, p); err != nil {
		return err
	}
	return render(a.window, a.overlayText(), p, pickMonitor(a.screens, p.Monitor))
}

func (a *app) windowProc(window, msg, wparam, lparam uintptr) uintptr {
	if a.tray.taskbarCreated != 0 && msg == a.tray.taskbarCreated && !a.closing {
		a.tray.registered = false
		a.tray.nextUpdate = time.Time{}
		a.tray.update(time.Now(), a.trayTip())
		return 0
	}
	switch msg {
	case 0x0111: // WM_COMMAND from the tray menu.
		if !a.closing && wparam >= trayOverlay && wparam <= trayImport && lparam == 0 {
			a.trayCommand(wparam)
			return 0
		}
	case wmTray:
		const wmContextMenu = 0x007b
		if !a.closing && a.tray.registered && uint16(lparam) == wmContextMenu && uint16(lparam>>16) == 1 {
			pos := point{int32(int16(wparam)), int32(int16(wparam >> 16))}
			if pos.x == -1 && pos.y == -1 {
				user.NewProc("GetCursorPos").Call(uintptr(unsafe.Pointer(&pos)))
			}
			command, err := a.trayMenu(pos)
			if err != nil {
				notice(window, err.Error(), 0x30)
			} else if command != 0 {
				user.NewProc("PostMessageW").Call(window, 0x0111, command, 0)
			}
		}
		return 0
	case wmInput:
		if !a.closing {
			a.raw(lparam)
		}
		// Windows releases foreground Raw Input resources in DefWindowProcW.
	case wmInputDeviceChange:
		if wparam == 2 {
			a.rawCounter.removeDevice(lparam)
			a.resetHookState()
		}
	case wmSessionChange:
		if wparam == 7 || wparam == 8 {
			clear(a.rawCounter.down)
			a.resetHookState()
		}
	case wmPowerBroadcast:
		if wparam == 4 || wparam == 18 {
			clear(a.rawCounter.down)
			a.resetHookState()
		}
	case wmDisplayChange, wmSettingChange:
		if screens, err := monitors(); err == nil {
			a.screens = screens
			if s := a.settings; s != nil && !s.filling {
				index := s.selected(setMonitor)
				if index >= 0 && index < len(s.monitorIDs) {
					s.fillMonitors(screens, s.monitorIDs[index])
				}
			}
		}
		a.dirty = true
	case wmDPIChanged:
		a.dirty = true
	case wmTimer:
		if a.closing {
			return 0
		}
		wasFull := a.total == math.MaxUint64
		now := time.Now()
		a.refreshInput(now)
		if !now.Before(a.tray.nextUpdate) {
			a.tray.update(now, a.trayTip())
		}
		if a.dirty && (!a.overlayHidden || a.settings != nil) {
			a.dirty = false
			if err := a.renderOverlay(); err != nil {
				a.failure = err
				a.exit(window)
				return 0
			}
		}
		if !wasFull && a.total == math.MaxUint64 {
			notice(window, "The counter has reached its maximum value.", 0x30)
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
	if a.closing {
		return
	}
	a.closing = true
	if a.settings != nil {
		user.NewProc("DestroyWindow").Call(a.settings.window)
	}
	if a.tray.data.window != 0 {
		a.tray.notify(2) // NIM_DELETE
	}
	if a.hook != nil {
		a.failure = errors.Join(a.failure, a.hook.close())
	}
	// Stop the producer before taking the last authoritative snapshot.
	if s, ok := a.inputSnapshot(); ok {
		a.addCount(a.router.delta(s))
	}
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
	a := app{store: s, rawCounter: counter{down: make(map[key]struct{})}, total: s.last, diagnostics: diagnostics}
	go s.run()
	defer func() { err = errors.Join(err, s.close()) }()
	a.preferencesPath = filepath.Join(local, "KeyMeter", "config.json")
	var preferencesErr error
	a.applied, preferencesErr = loadPreferences(a.preferencesPath)
	a.screens, err = monitors()
	if err != nil {
		return err
	}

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
			err = errors.Join(err, a.failure)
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
	if hook, hookErr := startKeyboardHook(diagnostics); hookErr == nil {
		a.hook = hook
		a.router.useHook = hook.installed.Load()
		a.router.nextRetry = time.Now().Add(hookRetryInterval)
	}
	if err := a.renderOverlay(); err != nil {
		return err
	}
	a.tray, err = newTray(a.window)
	if err != nil {
		return err
	}
	a.tray.update(time.Now(), a.trayTip())
	if _, err := checked(user.NewProc("SetTimer"), a.window, 1, 80, 0); err != nil {
		return err
	}
	user.NewProc("ShowWindow").Call(a.window, 4)
	if preferencesErr != nil {
		notice(a.window, preferencesErr.Error()+"\nUsing default settings.", 0x30)
	}
	if recovered {
		notice(a.window, "The previous count was recovered from the backup.", 0x30)
	}
	if a.total == math.MaxUint64 {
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
		if a.settings != nil {
			handled, _, _ := user.NewProc("IsDialogMessageW").Call(a.settings.window, uintptr(unsafe.Pointer(&msg)))
			if handled != 0 {
				continue
			}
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
