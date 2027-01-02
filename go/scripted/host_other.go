//go:build !windows

package main

import (
	"errors"
	"fmt"
	"os"
)

func runPlatform(startMinimized bool, customDataDir string) error {
	return errors.New("Linux and macOS desktop backends are planned for Phase 2")
}

func showFatalError(title, msg string) {
	fmt.Fprintf(os.Stderr, "%s: %s\n", title, msg)
}

func protectSecret(plain []byte) ([]byte, error) {
	out := make([]byte, len(plain))
	copy(out, plain)
	return out, nil
}

func unprotectSecret(cipher []byte) ([]byte, error) {
	out := make([]byte, len(cipher))
	copy(out, cipher)
	return out, nil
}

func getClipboardText() string {
	return ""
}

func setClipboardText(text string) error {
	return nil
}
