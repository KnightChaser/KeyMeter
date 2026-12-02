package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
	"unicode/utf16"
)

type preferences struct {
	Label                                          string `json:"label,omitempty"`
	Version                                        int
	Font                                           string
	Size, Weight                                   int
	TextColor, BackgroundColor                     uint32
	Opacity, BackgroundOpacity                     int
	Background, Topmost, ClickThrough, GroupDigits bool
	Radius, Padding, MarginX, MarginY              int
	Monitor                                        string
	Anchor                                         int
}

func defaultPreferences() preferences {
	return preferences{Version: 1, Font: "Segoe UI", Size: 24, Weight: 600, TextColor: 0xffffff,
		BackgroundColor: 0x181818, Opacity: 100, BackgroundOpacity: 60, Topmost: true,
		ClickThrough: true, GroupDigits: true, Radius: 6, Padding: 8, MarginX: 16, MarginY: 16}
}

func (p preferences) validate() error {
	if len([]rune(p.Label)) > 80 || strings.ContainsAny(p.Label, "\x00\r\n") {
		return errors.New("the overlay label must be a single line of at most 80 characters")
	}
	if p.Version != 1 || strings.TrimSpace(p.Font) == "" || strings.ContainsRune(p.Font, 0) || len(utf16.Encode([]rune(p.Font))) > 31 ||
		p.Size < 8 || p.Size > 96 || p.Weight < 1 || p.Weight > 1000 ||
		p.TextColor > 0xffffff || p.BackgroundColor > 0xffffff ||
		p.Opacity < 10 || p.Opacity > 100 || p.BackgroundOpacity < 0 || p.BackgroundOpacity > 100 ||
		p.Radius < 0 || p.Radius > 24 || p.Padding < 0 || p.Padding > 32 ||
		p.MarginX < 0 || p.MarginX > 256 || p.MarginY < 0 || p.MarginY > 256 ||
		p.Anchor < 0 || p.Anchor > 3 {
		return errors.New("settings are out of range or use an unsupported format")
	}
	return nil
}

func loadPreferences(path string) (preferences, error) {
	p := defaultPreferences()
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return p, nil
	}
	if err == nil {
		err = json.Unmarshal(data, &p)
	}
	if err == nil {
		err = p.validate()
	}
	if err != nil {
		return defaultPreferences(), fmt.Errorf("load settings: %w", err)
	}
	return p, nil
}
