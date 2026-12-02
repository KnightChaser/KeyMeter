package main

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
	"syscall"
	"unsafe"
)

const settingsClass = "KeyMeter.Settings"

const (
	setFont = 100 + iota
	setSize
	setWeight
	setText
	setOpacity
	setBackground
	setBGColor
	setBGOpacity
	setRadius
	setPadding
	setGroup
	setMonitor
	setAnchor
	setMarginX
	setMarginY
	setTopmost
	setClick
	setTextPicker
	setBGPicker
	setDefaults
	setApply
	setOK
	setCancel
	setStartup
	setLabel
)

var (
	createControl = user.NewProc("CreateWindowExW")
	sendControl   = user.NewProc("SendMessageW")
	weightLabels  = []string{"Regular", "Medium", "Semibold", "Bold"}
	weights       = []int{400, 500, 600, 700}
	anchors       = []string{"Bottom right", "Bottom left", "Top right", "Top left"}
)

type settingsWindow struct {
	window, instance, font uintptr
	dpi                    uintptr
	controls               map[int]uintptr
	monitorIDs             []string
	fontName               string
	filling                bool
	startupAvailable       bool
}

func (a *app) showSettings() error {
	if a.settings != nil {
		user.NewProc("SetForegroundWindow").Call(a.settings.window)
		return nil
	}
	instance, err := checked(kernel.NewProc("GetModuleHandleW"), 0)
	if err != nil {
		return err
	}
	if !a.settingsClassRegistered {
		cursor, _, _ := user.NewProc("LoadCursorW").Call(0, 32512)
		icon, _, _ := user.NewProc("LoadIconW").Call(instance, 101)
		wc := windowClass{callback: syscall.NewCallback(a.settingsProc), instance: instance, icon: icon, cursor: cursor, brush: 6, name: wide(settingsClass)}
		if _, err := checked(user.NewProc("RegisterClassW"), uintptr(unsafe.Pointer(&wc))); err != nil {
			return err
		}
		a.settingsClassRegistered = true
	}
	list, err := monitors()
	if err != nil {
		return err
	}
	screen := pickMonitor(list, "")
	dpi := screen.dpi()
	const style = 0x00ca0000 // Caption, system menu, minimize box.
	bounds := rect{right: scaleDIP(550, dpi), bottom: scaleDIP(474, dpi)}
	if _, err := checked(user.NewProc("AdjustWindowRectExForDpi"), uintptr(unsafe.Pointer(&bounds)), style, 0, 0, dpi); err != nil {
		return err
	}
	w, h := bounds.right-bounds.left, bounds.bottom-bounds.top
	x, y := screen.work.left+max(0, (screen.work.right-screen.work.left-w)/2), screen.work.top+max(0, (screen.work.bottom-screen.work.top-h)/2)
	window, err := checked(createControl, 0, uintptr(unsafe.Pointer(wide(settingsClass))), uintptr(unsafe.Pointer(wide("KeyMeter Settings"))),
		style, uintptr(x), uintptr(y), uintptr(w), uintptr(h), 0, 0, instance, 0)
	if err != nil {
		return err
	}
	s := &settingsWindow{window: window, instance: instance, dpi: dpi, controls: make(map[int]uintptr), filling: true}
	a.settings = s
	s.font, err = checked(gdi.NewProc("CreateFontW"), uintptr(-scaleDIP(16, dpi)), 0, 0, 0,
		400, 0, 0, 0, 1, 0, 0, 4, 0, uintptr(unsafe.Pointer(wide("Segoe UI"))))
	if err == nil {
		err = s.build()
	}
	if err != nil {
		user.NewProc("DestroyWindow").Call(window)
		return err
	}
	s.fill(a.applied, list)
	command, startupErr := readStartup(runKey)
	s.startupAvailable = startupErr == nil
	if command != "" {
		sendControl.Call(s.controls[setStartup], 0xf1, 1, 0)
	}
	if startupErr != nil {
		s.setText(setStartup, "Windows startup registration unavailable")
		user.NewProc("EnableWindow").Call(s.controls[setStartup], 0)
	}
	user.NewProc("ShowWindow").Call(window, 5)
	user.NewProc("SetForegroundWindow").Call(window)
	user.NewProc("SetFocus").Call(s.controls[setFont])
	if a.overlayHidden {
		a.dirty = true
		user.NewProc("ShowWindow").Call(a.window, 4)
	}
	return nil
}

func (s *settingsWindow) build() error {
	type item struct {
		id          int
		class, text string
		x, y, w, h  int
		style       uintptr
	}
	const edit, button, check, combo = 0x10080, 0x10000, 0x10003, 0x10003 | 0x200000
	items := []item{
		{0, "STATIC", "Appearance", 20, 14, 510, 22, 0},
		{0, "STATIC", "Font", 20, 45, 140, 22, 0}, {setFont, "BUTTON", "", 160, 40, 369, 28, button},
		{0, "STATIC", "Size (8–96 pt)", 20, 80, 138, 22, 0}, {setSize, "EDIT", "", 160, 75, 80, 26, edit},
		{0, "STATIC", "Weight", 280, 80, 95, 22, 0}, {setWeight, "COMBOBOX", "", 385, 75, 144, 144, combo},
		{0, "STATIC", "Text color (HEX)", 20, 112, 138, 22, 0}, {setText, "EDIT", "", 160, 107, 80, 26, edit},
		{setTextPicker, "BUTTON", "…", 246, 107, 29, 26, button},
		{0, "STATIC", "Opacity (%)", 280, 112, 100, 22, 0}, {setOpacity, "EDIT", "", 385, 107, 144, 26, edit},
		{setBackground, "BUTTON", "Show background", 20, 139, 171, 24, check},
		{0, "STATIC", "Background (HEX)", 20, 172, 138, 22, 0}, {setBGColor, "EDIT", "", 160, 167, 80, 26, edit},
		{setBGPicker, "BUTTON", "…", 246, 167, 29, 26, button},
		{0, "STATIC", "BG opacity (%)", 280, 172, 100, 22, 0}, {setBGOpacity, "EDIT", "", 385, 167, 144, 26, edit},
		{0, "STATIC", "Corner radius", 20, 204, 138, 22, 0}, {setRadius, "EDIT", "", 160, 199, 80, 26, edit},
		{0, "STATIC", "Padding", 280, 204, 100, 22, 0}, {setPadding, "EDIT", "", 385, 199, 144, 26, edit},
		{setTopmost, "BUTTON", "Always on top", 20, 231, 135, 24, check},
		{setClick, "BUTTON", "Click through", 163, 231, 133, 24, check},
		{setGroup, "BUTTON", "Thousands separator", 311, 231, 215, 24, check},
		{0, "STATIC", "Position", 20, 264, 510, 22, 0},
		{0, "STATIC", "Monitor", 20, 294, 70, 22, 0}, {setMonitor, "COMBOBOX", "", 95, 289, 178, 145, combo},
		{0, "STATIC", "Anchor", 280, 294, 100, 22, 0}, {setAnchor, "COMBOBOX", "", 385, 289, 144, 145, combo},
		{0, "STATIC", "Margin X", 20, 327, 138, 22, 0}, {setMarginX, "EDIT", "", 160, 322, 80, 26, edit},
		{0, "STATIC", "Margin Y", 280, 327, 100, 22, 0}, {setMarginY, "EDIT", "", 385, 322, 144, 26, edit},
		{setStartup, "BUTTON", "Start KeyMeter when I sign in to Windows", 20, 351, 509, 24, check},
		{0, "STATIC", "Overlay label (optional)", 20, 384, 160, 22, 0},
		{setLabel, "EDIT", "", 185, 379, 344, 26, edit},
		{0, "STATIC", "Changes preview on the overlay. Layout dimensions use DIPs.", 20, 410, 510, 22, 0},
		{setDefaults, "BUTTON", "Restore defaults", 20, 436, 135, 28, button},
		{setApply, "BUTTON", "Apply", 270, 436, 80, 28, button},
		{setOK, "BUTTON", "OK", 358, 436, 80, 28, button | 1},
		{setCancel, "BUTTON", "Cancel", 446, 436, 83, 28, button},
	}
	for _, spec := range items {
		ex := uintptr(0)
		if spec.class == "EDIT" {
			ex = 0x200 // WS_EX_CLIENTEDGE
		}
		control, err := checked(createControl, ex, uintptr(unsafe.Pointer(wide(spec.class))), uintptr(unsafe.Pointer(wide(spec.text))),
			0x50000000|spec.style, uintptr(scaleDIP(spec.x, s.dpi)), uintptr(scaleDIP(spec.y, s.dpi)),
			uintptr(scaleDIP(spec.w, s.dpi)), uintptr(scaleDIP(spec.h, s.dpi)), s.window, uintptr(spec.id), s.instance, 0)
		if err != nil {
			return err
		}
		sendControl.Call(control, 0x30, s.font, 0) // WM_SETFONT
		if spec.id != 0 {
			s.controls[spec.id] = control
		}
	}
	return nil
}

func (s *settingsWindow) setText(id int, value string) {
	user.NewProc("SetWindowTextW").Call(s.controls[id], uintptr(unsafe.Pointer(wide(value))))
}

func (s *settingsWindow) text(id int) string {
	var buf [162]uint16
	n, _, _ := user.NewProc("GetWindowTextW").Call(s.controls[id], uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
	return syscall.UTF16ToString(buf[:n])
}

func (s *settingsWindow) setCombo(id int, choices []string, selected int) {
	control := s.controls[id]
	sendControl.Call(control, 0x14b, 0, 0) // CB_RESETCONTENT
	for _, item := range choices {
		sendControl.Call(control, 0x143, 0, uintptr(unsafe.Pointer(wide(item))))
	}
	sendControl.Call(control, 0x14e, uintptr(selected), 0) // CB_SETCURSEL
}

func (s *settingsWindow) selected(id int) int {
	i, _, _ := sendControl.Call(s.controls[id], 0x147, 0, 0)
	return int(int32(i))
}

func (s *settingsWindow) fill(p preferences, list []monitor) {
	s.filling = true
	defer func() { s.filling = false }()
	s.fontName = p.Font
	s.setText(setLabel, p.Label)
	s.setText(setFont, p.Font+"…")
	for id, value := range map[int]int{setSize: p.Size, setOpacity: p.Opacity, setBGOpacity: p.BackgroundOpacity,
		setRadius: p.Radius, setPadding: p.Padding, setMarginX: p.MarginX, setMarginY: p.MarginY} {
		s.setText(id, strconv.Itoa(value))
	}
	s.setText(setText, fmt.Sprintf("#%06X", p.TextColor))
	s.setText(setBGColor, fmt.Sprintf("#%06X", p.BackgroundColor))
	for id, enabled := range map[int]bool{setBackground: p.Background, setTopmost: p.Topmost, setClick: p.ClickThrough, setGroup: p.GroupDigits} {
		var state uintptr
		if enabled {
			state = 1
		}
		sendControl.Call(s.controls[id], 0xf1, state, 0)
	}
	weight := 0
	for i := range weights {
		if weights[i] <= p.Weight {
			weight = i
		}
	}
	s.setCombo(setWeight, weightLabels, weight)
	s.setCombo(setAnchor, anchors, p.Anchor)
	s.fillMonitors(list, p.Monitor)
}

func (s *settingsWindow) fillMonitors(list []monitor, device string) {
	labels := []string{"Primary monitor"}
	s.monitorIDs = []string{""}
	selected := 0
	for _, m := range list {
		labels = append(labels, strings.TrimLeft(m.device, "\\."))
		s.monitorIDs = append(s.monitorIDs, m.device)
		if m.device == device {
			selected = len(labels) - 1
		}
	}
	if device != "" && selected == 0 {
		labels = append(labels, strings.TrimLeft(device, "\\.")+" (disconnected)")
		s.monitorIDs = append(s.monitorIDs, device)
		selected = len(labels) - 1
	}
	s.setCombo(setMonitor, labels, selected)
}

func (s *settingsWindow) checked(id int) bool {
	value, _, _ := sendControl.Call(s.controls[id], 0xf0, 0, 0)
	return value == 1
}

func (s *settingsWindow) read() (preferences, error) {
	p := preferences{Version: 1, Font: s.fontName, Label: strings.TrimSpace(s.text(setLabel)), Background: s.checked(setBackground),
		GroupDigits: s.checked(setGroup), Topmost: s.checked(setTopmost), ClickThrough: s.checked(setClick)}
	for id, field := range map[int]*int{setSize: &p.Size, setOpacity: &p.Opacity, setBGOpacity: &p.BackgroundOpacity,
		setRadius: &p.Radius, setPadding: &p.Padding, setMarginX: &p.MarginX, setMarginY: &p.MarginY} {
		value, err := strconv.Atoi(strings.TrimSpace(s.text(id)))
		if err != nil {
			return p, fmt.Errorf("Enter whole numbers in all numeric fields.")
		}
		*field = value
	}
	for id, field := range map[int]*uint32{setText: &p.TextColor, setBGColor: &p.BackgroundColor} {
		text := strings.TrimPrefix(strings.TrimSpace(s.text(id)), "#")
		value, err := strconv.ParseUint(text, 16, 24)
		if len(text) != 6 || err != nil {
			return p, fmt.Errorf("Enter six hexadecimal digits for each color.")
		}
		*field = uint32(value)
	}
	weight, monitorIndex := s.selected(setWeight), s.selected(setMonitor)
	if weight < 0 || weight >= len(weights) || monitorIndex < 0 || monitorIndex >= len(s.monitorIDs) {
		return p, fmt.Errorf("Select a font weight and monitor.")
	}
	p.Weight, p.Monitor, p.Anchor = weights[weight], s.monitorIDs[monitorIndex], s.selected(setAnchor)
	return p, p.validate()
}

var commonDialogs = syscall.NewLazyDLL("comdlg32.dll")

type logFont struct {
	height, width, escapement, orientation, weight int32
	style                                          [8]byte
	face                                           [32]uint16
}

type fontDialog struct {
	size                                      uint32
	owner, dc                                 uintptr
	font                                      *logFont
	pointSize                                 int32
	flags, color                              uint32
	userData, hook, template, instance, style uintptr
	fontType                                  uint16
	minSize, maxSize                          int32
}

func (s *settingsWindow) chooseFont() {
	size, _ := strconv.Atoi(s.text(setSize))
	size = max(8, min(96, size))
	weight := max(0, s.selected(setWeight))
	font := logFont{height: -int32((uintptr(size)*s.dpi + 36) / 72), weight: int32(weights[weight])}
	name, _ := syscall.UTF16FromString(s.fontName)
	copy(font.face[:], name)
	const initializeFont, limitSize, existingFonts, horizontalFonts = 0x40, 0x2000, 0x10000, 0x1000000
	dlg := fontDialog{size: uint32(unsafe.Sizeof(fontDialog{})), owner: s.window, font: &font,
		pointSize: int32(size * 10), flags: initializeFont | limitSize | existingFonts | horizontalFonts, minSize: 8, maxSize: 96}
	if ok, _, _ := commonDialogs.NewProc("ChooseFontW").Call(uintptr(unsafe.Pointer(&dlg))); ok != 0 {
		s.filling = true
		s.fontName = syscall.UTF16ToString(font.face[:])
		s.setText(setFont, s.fontName+"…")
		s.setText(setSize, strconv.Itoa(int(dlg.pointSize+5)/10))
		closest := 0
		for i, weight := range weights {
			if int(font.weight) >= weight-50 {
				closest = i
			}
		}
		sendControl.Call(s.controls[setWeight], 0x14e, uintptr(closest), 0)
		s.filling = false
	}
}

type colorDialog struct {
	size                 uint32
	owner, instance      uintptr
	result               uint32
	colors               *[16]uint32
	flags                uint32
	data, hook, template uintptr
}

func reverseRGB(c uint32) uint32 { return c>>16&255 | c&0xff00 | (c&255)<<16 }

func (s *settingsWindow) chooseColor(id int) {
	value, _ := strconv.ParseUint(strings.TrimPrefix(strings.TrimSpace(s.text(id)), "#"), 16, 24)
	var colors [16]uint32
	dlg := colorDialog{size: uint32(unsafe.Sizeof(colorDialog{})), owner: s.window,
		result: reverseRGB(uint32(value)), colors: &colors, flags: 3}
	if ok, _, _ := commonDialogs.NewProc("ChooseColorW").Call(uintptr(unsafe.Pointer(&dlg))); ok != 0 {
		s.setText(id, fmt.Sprintf("#%06X", reverseRGB(dlg.result)))
	}
}

func (a *app) settingsProc(window, msg, wparam, lparam uintptr) uintptr {
	s := a.settings
	if s != nil && s.window == window {
		switch msg {
		case wmClose:
			user.NewProc("DestroyWindow").Call(window)
			return 0
		case wmDestroy:
			if s.font != 0 {
				gdi.NewProc("DeleteObject").Call(s.font)
			}
			a.settings, a.preview = nil, nil
			a.dirty = true
			if a.overlayHidden {
				user.NewProc("ShowWindow").Call(a.window, 0)
			}
			return 0
		case 0x0111: // WM_COMMAND
			if s.filling {
				return 0
			}
			id, event := int(uint16(wparam)), uint16(wparam>>16)
			switch id {
			case setCancel, 2:
				user.NewProc("DestroyWindow").Call(window)
				return 0
			case setApply, setOK, 1:
				p, err := s.read()
				if err == nil {
					err = a.saveSettings(p, s)
				}
				if err != nil {
					notice(window, "Could not apply settings.\n\n"+err.Error(), 0x30)
				} else {
					a.applied, a.preview, a.dirty = p, nil, true
					if id != setApply {
						user.NewProc("DestroyWindow").Call(window)
					}
				}
				return 0
			case setDefaults:
				s.fill(defaultPreferences(), a.screens)
			case setFont:
				if event == 0 {
					s.chooseFont()
				}
			case setTextPicker:
				if event == 0 {
					s.chooseColor(setText)
				}
			case setBGPicker:
				if event == 0 {
					s.chooseColor(setBGColor)
				}
			default:
				if event != 0 && event != 1 && event != 0x300 {
					return 0
				}
			}
			if p, err := s.read(); err == nil {
				a.preview, a.dirty = &p, true
			}
			return 0
		}
	}
	result, _, _ := defWindowProc.Call(window, msg, wparam, lparam)
	return result
}

func (a *app) saveSettings(p preferences, s *settingsWindow) error {
	if !s.startupAvailable {
		return writeJSON(a.preferencesPath, p)
	}
	before, err := readStartup(runKey)
	if err != nil {
		return err
	}
	after := ""
	if s.checked(setStartup) {
		after, err = startupCommand()
		if err != nil {
			return err
		}
	}
	if before == after {
		return writeJSON(a.preferencesPath, p)
	}
	if err := writeStartup(runKey, after); err != nil {
		return err
	}
	if err := writeJSON(a.preferencesPath, p); err != nil {
		if rollbackErr := writeStartup(runKey, before); rollbackErr != nil {
			return errors.Join(err, fmt.Errorf("restore previous startup setting: %w", rollbackErr))
		}
		return err
	}
	return nil
}
