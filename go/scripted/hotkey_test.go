package main

import "testing"

func TestParseHotkeySpec(t *testing.T) {
	cases := []struct {
		spec     string
		wantMods uint32
		wantVK   uint32
		wantNorm string
		wantOK   bool
	}{
		{"Ctrl+Alt+W", hkModControl | hkModAlt, 'W', "Ctrl+Alt+W", true},
		{"  ctrl + shift + f12 ", hkModControl | hkModShift, 0x7B, "Ctrl+Shift+F12", true},
		{"Alt+Space", hkModAlt, 0x20, "Alt+Space", true},
		{"Win+Alt+`", hkModAlt | hkModWin, 0xC0, "Alt+Win+`", true},
		{"", 0, 0, "", false},
		{"Disabled", 0, 0, "", false},
		{"W", 0, 0, "", false},           // missing modifier
		{"Ctrl+Alt", 0, 0, "", false},    // missing key
		{"Ctrl+BadKey", 0, 0, "", false}, // unknown key
	}

	for _, tc := range cases {
		mods, vk, norm, ok := parseHotkeySpec(tc.spec)
		if ok != tc.wantOK {
			t.Fatalf("parseHotkeySpec(%q) ok=%v, want %v", tc.spec, ok, tc.wantOK)
		}
		if ok && (mods != tc.wantMods || vk != tc.wantVK || norm != tc.wantNorm) {
			t.Fatalf("parseHotkeySpec(%q) = (0x%x, 0x%x, %q), want (0x%x, 0x%x, %q)",
				tc.spec, mods, vk, norm, tc.wantMods, tc.wantVK, tc.wantNorm)
		}
	}
}
