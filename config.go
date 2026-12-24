package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

type config struct {
	Sound           bool   `json:"sound"`
	Volume          int    `json:"volume"` // 0 = very soft, 1 = soft, 2 = medium
	Autostart       bool   `json:"autostart"`
	SwapHotkey      string `json:"swap_hotkey"`
	TranslateHotkey string `json:"translate_hotkey"`
}

func defaultConfig() config {
	return config{Sound: true, Volume: 1, Autostart: true, SwapHotkey: "Alt+L", TranslateHotkey: "Alt+P"}
}

func configPath() string {
	dir, err := os.UserConfigDir()
	if err != nil {
		dir = "."
	}
	return filepath.Join(dir, "ThaiKeyHelper", "config.json")
}

func loadConfig(path string) (config, error) {
	c := defaultConfig()
	b, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return c, nil
	}
	if err == nil {
		err = json.Unmarshal([]byte(strings.TrimPrefix(string(b), "\ufeff")), &c)
	}
	if err != nil {
		return defaultConfig(), err
	}
	c.Volume = min(max(c.Volume, 0), 2)
	return c, nil
}

func saveConfig(path string, c config) error {
	b, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, b, 0o644)
}

const (
	modAlt   = 1
	modCtrl  = 2
	modShift = 4
	modWin   = 8
)

// parseHotkey understands e.g. "Alt+L", "Ctrl+Shift+F9".
func parseHotkey(s string) (mods, vk uint32, err error) {
	for _, p := range strings.Split(strings.ToUpper(s), "+") {
		p = strings.TrimSpace(p)
		var n int
		switch {
		case p == "ALT":
			mods |= modAlt
		case p == "CTRL":
			mods |= modCtrl
		case p == "SHIFT":
			mods |= modShift
		case p == "WIN":
			mods |= modWin
		case vk != 0:
			return 0, 0, fmt.Errorf("ปุ่มลัดไม่ถูกต้อง: %q", s)
		case len(p) == 1 && (p[0] >= 'A' && p[0] <= 'Z' || p[0] >= '0' && p[0] <= '9'):
			vk = uint32(p[0])
		default:
			if _, e := fmt.Sscanf(p, "F%d", &n); e != nil || n < 1 || n > 24 || p != fmt.Sprintf("F%d", n) {
				return 0, 0, fmt.Errorf("ปุ่มลัดไม่ถูกต้อง: %q", s)
			}
			vk = uint32(0x6F + n)
		}
	}
	// A bare letter (or Shift+letter) would make that letter impossible to type.
	if vk == 0 || (vk < 0x70 && mods&^modShift == 0) {
		return 0, 0, fmt.Errorf("ปุ่มลัดไม่ถูกต้อง: %q", s)
	}
	return mods, vk, nil
}
