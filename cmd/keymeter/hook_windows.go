package main

import (
	"runtime"
	"sync/atomic"
	"syscall"
	"unsafe"
)

const wmReinstallHook = 0x8001

// Only the leading fields of KBDLLHOOKSTRUCT are used.
type hookKeyData struct {
	vk, scan, flags uint32
}

type hookKeys struct {
	down [768]bool
	held int32
}

func (k *hookKeys) update(data hookKeyData, up bool) bool {
	index := data.scan
	if index == 0 || index > 0xff {
		index = 512 + data.vk
	} else {
		index |= (data.flags & 1) << 8 // LLKHF_EXTENDED
	}
	if k.down[index] == !up {
		return false
	}
	k.down[index] = !up
	if up {
		k.held--
		return false
	}
	k.held++
	return true
}

type keyboardHook struct {
	thread      uintptr
	done        chan struct{}
	diagnostics bool
	presses     atomic.Uint64
	reset       atomic.Uint32

	// The hook thread is the only writer. The sequence lets the UI take a
	// consistent snapshot without making the callback wait for a reader.
	sequence                           atomic.Uint64
	total, downs, activity, generation atomic.Uint64
	downsAtInstall                     atomic.Uint64
	held                               atomic.Int32
	installed                          atomic.Bool
}

func (h *keyboardHook) sample() (hookSample, bool) {
	before := h.sequence.Load()
	s := hookSample{total: h.total.Load(), downs: h.downs.Load(), downsAtInstall: h.downsAtInstall.Load(), activity: h.activity.Load(),
		generation: h.generation.Load(), held: h.held.Load(), installed: h.installed.Load()}
	return s, before%2 == 0 && before == h.sequence.Load()
}

func startKeyboardHook(diagnostics bool) (*keyboardHook, error) {
	h := &keyboardHook{done: make(chan struct{}), diagnostics: diagnostics}
	ready := make(chan error)
	go h.run(ready)
	if err := <-ready; err != nil {
		<-h.done
		return nil, err
	}
	return h, nil
}

func (h *keyboardHook) run(ready chan<- error) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	defer close(h.done)
	h.thread, _, _ = kernel.NewProc("GetCurrentThreadId").Call()

	var msg message
	user.NewProc("PeekMessageW").Call(uintptr(unsafe.Pointer(&msg)), 0, 0, 0, 0)
	module, err := checked(kernel.NewProc("GetModuleHandleW"), 0)
	if err != nil {
		ready <- err
		return
	}
	callNext := user.NewProc("CallNextHookEx")
	if err := callNext.Find(); err != nil {
		ready <- err
		return
	}
	keys := hookKeys{}
	var resetSeen uint32
	callback := syscall.NewCallback(func(code, kind uintptr, data unsafe.Pointer) uintptr {
		if code == 0 {
			h.keyboardEvent(&keys, &resetSeen, kind, (*hookKeyData)(data))
		}
		result, _, _ := callNext.Call(0, code, kind, uintptr(data))
		return result
	})
	setHook := user.NewProc("SetWindowsHookExW")
	unhook := user.NewProc("UnhookWindowsHookEx")
	var handle uintptr
	install := func() {
		if handle != 0 {
			// A hook that Windows silently removed may already be invalid.
			ok, _, unhookErr := unhook.Call(handle)
			const invalidHookHandle = syscall.Errno(1404)
			if ok == 0 && unhookErr != invalidHookHandle {
				h.sequence.Add(1)
				h.installed.Store(false)
				h.sequence.Add(1)
				return
			}
		}
		keys = hookKeys{}
		handle, _, _ = setHook.Call(13, callback, module, 0) // WH_KEYBOARD_LL
		h.sequence.Add(1)
		h.held.Store(0)
		h.downsAtInstall.Store(h.downs.Load())
		h.generation.Add(1)
		h.installed.Store(handle != 0)
		h.sequence.Add(1)
	}
	defer func() {
		if handle != 0 {
			unhook.Call(handle)
		}
		h.sequence.Add(1)
		h.installed.Store(false)
		h.sequence.Add(1)
	}()
	install()
	ready <- nil

	getMessage := user.NewProc("GetMessageW")
	for {
		n, _, _ := getMessage.Call(uintptr(unsafe.Pointer(&msg)), 0, 0, 0)
		if int32(n) <= 0 {
			return
		}
		if msg.id == wmReinstallHook {
			install()
		}
	}
}

func (h *keyboardHook) keyboardEvent(keys *hookKeys, resetSeen *uint32, kind uintptr, data *hookKeyData) {
	down := kind == 0x0100 || kind == 0x0104 // WM_KEYDOWN or WM_SYSKEYDOWN.
	up := kind == 0x0101 || kind == 0x0105   // WM_KEYUP or WM_SYSKEYUP.
	if h.diagnostics && down {
		h.presses.Add(1)
	}
	if (!down && !up) || data == nil || data.flags&0x10 != 0 || data.vk == 0 || data.vk >= 0xff {
		return
	}
	if epoch := h.reset.Load(); epoch != *resetSeen {
		*keys = hookKeys{}
		*resetSeen = epoch
	}
	h.sequence.Add(1)
	h.activity.Add(1)
	if down {
		h.downs.Add(1)
	}
	if keys.update(*data, up) {
		h.total.Add(1)
	}
	h.held.Store(keys.held)
	h.sequence.Add(1)
}

func (h *keyboardHook) reinstall() {
	// Failure to post leaves the app on Raw Input and eligible to retry.
	user.NewProc("PostThreadMessageW").Call(h.thread, wmReinstallHook, 0, 0)
}

func (h *keyboardHook) close() error {
	select {
	case <-h.done:
		return nil
	default:
	}
	if _, err := checked(user.NewProc("PostThreadMessageW"), h.thread, 0x0012, 0, 0); err != nil { // WM_QUIT
		return err
	}
	<-h.done
	return nil
}
