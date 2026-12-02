package main

import (
	"runtime"
	"sync/atomic"
	"syscall"
	"unsafe"
)

type diagnosticHook struct {
	presses atomic.Uint64
	thread  uintptr
	done    chan struct{}
}

func startDiagnosticHook() (*diagnosticHook, error) {
	h := &diagnosticHook{done: make(chan struct{})}
	ready := make(chan error)
	go h.run(ready)
	if err := <-ready; err != nil {
		<-h.done
		return nil, err
	}
	return h, nil
}

func (h *diagnosticHook) run(ready chan<- error) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	defer close(h.done)
	h.thread, _, _ = kernel.NewProc("GetCurrentThreadId").Call()

	var msg message
	// Create the thread's message queue before publishing its ID to close().
	user.NewProc("PeekMessageW").Call(uintptr(unsafe.Pointer(&msg)), 0, 0, 0, 0)
	module, err := checked(kernel.NewProc("GetModuleHandleW"), 0)
	if err != nil {
		ready <- err
		return
	}
	callNext := user.NewProc("CallNextHookEx")
	callback := syscall.NewCallback(func(code, kind, data uintptr) uintptr {
		if code == 0 && (kind == 0x0100 || kind == 0x0104) { // WM_KEYDOWN or WM_SYSKEYDOWN.
			h.presses.Add(1)
		}
		// Pass the event through. The callback never reads the keyboard payload.
		result, _, _ := callNext.Call(0, code, kind, data)
		return result
	})
	handle, err := checked(user.NewProc("SetWindowsHookExW"), 13, callback, module, 0) // WH_KEYBOARD_LL
	if err != nil {
		ready <- err
		return
	}
	defer user.NewProc("UnhookWindowsHookEx").Call(handle)
	ready <- nil

	getMessage := user.NewProc("GetMessageW")
	for {
		n, _, _ := getMessage.Call(uintptr(unsafe.Pointer(&msg)), 0, 0, 0)
		if int32(n) <= 0 {
			return
		}
	}
}

func (h *diagnosticHook) close() error {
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
