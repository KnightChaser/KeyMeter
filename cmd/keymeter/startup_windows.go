package main

import (
	"errors"
	"fmt"
	"os"
	"syscall"
	"unsafe"
)

const runKey = "Software\\Microsoft\\Windows\\CurrentVersion\\Run"

var registry = syscall.NewLazyDLL("advapi32.dll")

func startupCommand() (string, error) {
	path, err := os.Executable()
	if err != nil {
		return "", err
	}
	command := "\"" + path + "\""
	value, err := syscall.UTF16FromString(command)
	if err != nil || len(value)-1 > 260 {
		return "", errors.New("executable path exceeds the Windows Run command limit")
	}
	return command, nil
}

func readStartup(key string) (string, error) {
	var text [261]uint16
	size := uint32(unsafe.Sizeof(text))
	result, _, _ := registry.NewProc("RegGetValueW").Call(syscall.HKEY_CURRENT_USER,
		uintptr(unsafe.Pointer(wide(key))), uintptr(unsafe.Pointer(wide("KeyMeter"))),
		2, 0, uintptr(unsafe.Pointer(&text[0])), uintptr(unsafe.Pointer(&size))) // RRF_RT_REG_SZ
	switch result {
	case 0:
		return syscall.UTF16ToString(text[:]), nil
	case 2:
		return "", nil
	default:
		return "", fmt.Errorf("read Windows startup registration: %w", syscall.Errno(result))
	}
}

func writeStartup(key, command string) error {
	var handle syscall.Handle
	path := wide(key)
	if command != "" {
		result, _, _ := registry.NewProc("RegCreateKeyExW").Call(syscall.HKEY_CURRENT_USER,
			uintptr(unsafe.Pointer(path)), 0, 0, 0, 2, 0, uintptr(unsafe.Pointer(&handle)), 0)
		if result != 0 {
			return fmt.Errorf("open Windows startup registration: %w", syscall.Errno(result))
		}
	} else if err := syscall.RegOpenKeyEx(syscall.HKEY_CURRENT_USER, path, 0, 2, &handle); err != nil {
		if errors.Is(err, syscall.ERROR_FILE_NOT_FOUND) {
			return nil
		}
		return fmt.Errorf("open Windows startup registration: %w", err)
	}
	defer syscall.RegCloseKey(handle)
	name := wide("KeyMeter")
	if command == "" {
		result, _, _ := registry.NewProc("RegDeleteValueW").Call(uintptr(handle), uintptr(unsafe.Pointer(name)))
		if result != 0 && result != 2 {
			return fmt.Errorf("disable Windows startup: %w", syscall.Errno(result))
		}
		return nil
	}
	text, err := syscall.UTF16FromString(command)
	if err != nil {
		return err
	}
	result, _, _ := registry.NewProc("RegSetValueExW").Call(uintptr(handle), uintptr(unsafe.Pointer(name)),
		0, 1, uintptr(unsafe.Pointer(&text[0])), uintptr(len(text)*2)) // REG_SZ
	if result != 0 {
		return fmt.Errorf("enable Windows startup: %w", syscall.Errno(result))
	}
	return nil
}
