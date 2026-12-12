package main

import (
	"strconv"
	"strings"
)

const (
	hkModAlt      uint32 = 0x0001
	hkModControl  uint32 = 0x0002
	hkModShift    uint32 = 0x0004
	hkModWin      uint32 = 0x0008
	hkModNoRepeat uint32 = 0x4000
)

func parseHotkeySpec(spec string) (mods uint32, vk uint32, normalized string, ok bool) {
	spec = strings.TrimSpace(spec)
	if spec == "" || strings.EqualFold(spec, "none") || strings.EqualFold(spec, "disabled") {
		return 0, 0, "", false
	}

	parts := strings.Split(spec, "+")
	var hasCtrl, hasAlt, hasShift, hasWin bool
	var keyLabel string

	for _, raw := range parts {
		tok := strings.TrimSpace(raw)
		if tok == "" {
			continue
		}
		upper := strings.ToUpper(tok)
		switch upper {
		case "CTRL", "CONTROL":
			hasCtrl = true
			mods |= hkModControl
		case "ALT":
			hasAlt = true
			mods |= hkModAlt
		case "SHIFT":
			hasShift = true
			mods |= hkModShift
		case "WIN", "WINDOWS", "META", "SUPER":
			hasWin = true
			mods |= hkModWin
		default:
			if vk != 0 {
				return 0, 0, "", false
			}
			parsedVK, parsedLabel, valid := parseHotkeyKeyToken(upper)
			if !valid {
				return 0, 0, "", false
			}
			vk = parsedVK
			keyLabel = parsedLabel
		}
	}

	if vk == 0 || mods == 0 {
		return 0, 0, "", false
	}

	var out []string
	if hasCtrl {
		out = append(out, "Ctrl")
	}
	if hasAlt {
		out = append(out, "Alt")
	}
	if hasShift {
		out = append(out, "Shift")
	}
	if hasWin {
		out = append(out, "Win")
	}
	out = append(out, keyLabel)
	return mods, vk, strings.Join(out, "+"), true
}

func parseHotkeyKeyToken(upper string) (uint32, string, bool) {
	if len(upper) == 1 {
		ch := upper[0]
		if ch >= 'A' && ch <= 'Z' {
			return uint32(ch), upper, true
		}
		if ch >= '0' && ch <= '9' {
			return uint32(ch), upper, true
		}
		if ch == '`' || ch == '~' {
			return 0xC0, "`", true // VK_OEM_3
		}
	}
	if strings.HasPrefix(upper, "F") && len(upper) >= 2 && len(upper) <= 3 {
		if n, err := strconv.Atoi(upper[1:]); err == nil && n >= 1 && n <= 12 {
			return uint32(0x70 + n - 1), upper, true
		}
	}
	switch upper {
	case "SPACE", "SPACEBAR":
		return 0x20, "Space", true
	case "TAB":
		return 0x09, "Tab", true
	case "TILDE", "BACKTICK", "GRAVE":
		return 0xC0, "`", true
	}
	return 0, "", false
}
