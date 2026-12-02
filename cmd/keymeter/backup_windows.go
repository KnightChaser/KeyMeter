package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"time"
	"unsafe"
)

type backup struct {
	Version  int          `json:"schema_version"`
	Count    *uint64      `json:"lifetime_count"`
	Settings *preferences `json:"overlay_settings"`
}

func makeBackup(count uint64, p preferences) backup {
	return backup{Version: 1, Count: &count, Settings: &p}
}

func readBackup(path string) (backup, error) {
	var b backup
	f, err := os.Open(path)
	if err != nil {
		return b, err
	}
	defer f.Close()
	const maxBackup = 64 * 1024
	data, err := io.ReadAll(io.LimitReader(f, maxBackup+1))
	if err != nil {
		return b, err
	}
	if len(data) > maxBackup {
		return b, errors.New("backup exceeds 64 KiB")
	}
	if err := json.Unmarshal(data, &b); err != nil {
		return b, err
	}
	if b.Version != 1 || b.Count == nil || b.Settings == nil {
		return b, errors.New("unsupported backup version or missing count/settings")
	}
	return b, b.Settings.validate()
}

type fileDialog struct {
	size                           uint32
	owner, instance                uintptr
	filter, customFilter           *uint16
	maxCustomFilter, filterIndex   uint32
	file                           *uint16
	maxFile                        uint32
	fileTitle                      *uint16
	maxFileTitle                   uint32
	directory, title               *uint16
	flags                          uint32
	fileOffset, extensionOffset    uint16
	defaultExt                     *uint16
	data, hook, template, reserved uintptr
	reservedNumber, flagsEx        uint32
}

func chooseBackupPath(owner uintptr, save bool) (string, error) {
	var name [32768]uint16
	filter := []uint16{'J', 'S', 'O', 'N', ' ', 'b', 'a', 'c', 'k', 'u', 'p', 's', 0, '*', '.', 'j', 's', 'o', 'n', 0, 0}
	const explorer, noChangeDir, pathMustExist = 0x80000, 8, 0x800
	dialog := fileDialog{size: uint32(unsafe.Sizeof(fileDialog{})), owner: owner, filter: &filter[0],
		file: &name[0], maxFile: uint32(len(name)), defaultExt: wide("json"),
		flags: explorer | noChangeDir | pathMustExist}
	proc := "GetOpenFileNameW"
	if save {
		proc = "GetSaveFileNameW"
		dialog.flags |= 2 // OFN_OVERWRITEPROMPT
		copy(name[:], syscall.StringToUTF16("KeyMeter-backup.json"))
	} else {
		dialog.flags |= 0x1000 // OFN_FILEMUSTEXIST
	}
	if ok, _, _ := commonDialogs.NewProc(proc).Call(uintptr(unsafe.Pointer(&dialog))); ok == 0 {
		if result, _, _ := commonDialogs.NewProc("CommDlgExtendedError").Call(); result != 0 {
			return "", fmt.Errorf("file dialog failed (0x%X)", result)
		}
		return "", nil
	}
	return syscall.UTF16ToString(name[:]), nil
}

func (a *app) manageBackup(export bool) {
	if a.backupBusy || a.settings != nil || a.store.restorePending.Load() {
		notice(a.window, "Close Settings or wait for the previous restore to finish before managing a backup.", 0x30)
		return
	}
	a.backupBusy = true
	defer func() { a.backupBusy = false }()
	path, err := chooseBackupPath(a.window, export)
	if err != nil {
		notice(a.window, err.Error(), 0x30)
		return
	}
	if path == "" || a.closing {
		return
	}
	if export {
		switch strings.ToLower(filepath.Base(path)) {
		case "config.json", "state.json", "state.json.bak", "restore.pending.json", "pre-import.json", "state.lock":
			notice(a.window, "Choose a backup filename such as KeyMeter-backup.json.", 0x30)
			return
		}
		a.refreshInput(time.Now())
		if err := writeJSON(path, makeBackup(a.total, a.applied)); err != nil {
			notice(a.window, "Could not export the backup.\n\n"+err.Error(), 0x30)
		}
		return
	}
	next, err := readBackup(path)
	if err != nil {
		notice(a.window, "Could not read the backup.\n\n"+err.Error(), 0x30)
		return
	}
	a.refreshInput(time.Now())
	a.importing = true
	defer func() {
		a.refreshInput(time.Now()) // Consume input observed while the dialog was open.
		a.importing = false
	}()
	current := makeBackup(a.total, a.applied)
	prompt := fmt.Sprintf("Current count: %s\nBackup count: %s\n\nReplace the count and overlay settings?",
		formatCount(a.total), formatCount(*next.Count))
	flags := uintptr(0x124) // Yes/No, question, default No.
	if *next.Count < a.total {
		prompt += "\n\nThis will lower your lifetime count."
		flags = 0x134
	}
	choice, _, _ := user.NewProc("MessageBoxW").Call(a.window, uintptr(unsafe.Pointer(wide(prompt))),
		uintptr(unsafe.Pointer(wide("Restore KeyMeter backup"))), flags)
	if choice != 6 || a.closing {
		return
	}
	committed, err := a.store.restore(current, next)
	if committed {
		a.total, a.applied, a.dirty = *next.Count, *next.Settings, true
		a.tray.nextUpdate = time.Time{}
	}
	if err != nil {
		label := "Could not import the backup."
		if committed {
			label = "Restore accepted. KeyMeter will retry saving it."
		}
		notice(a.window, label+"\n\n"+err.Error(), 0x30)
	}
}
