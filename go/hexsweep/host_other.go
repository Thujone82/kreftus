//go:build !windows

package main

import (
	"errors"
	"fmt"
	"os"
)

func runPlatform(_ string) error {
	return errors.New("Linux GTK3/WebKit2GTK desktop backend is planned for Phase 2")
}

func showFatalError(title, msg string) {
	fmt.Fprintf(os.Stderr, "%s: %s\n", title, msg)
}
