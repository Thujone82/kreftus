package main

import (
	"flag"
	"fmt"
	"os"
	"runtime/debug"
)

func main() {
	// Keep Go's heap compact and scavenge unused pages promptly for a long-running tray resident app.
	debug.SetGCPercent(50)
	debug.SetMemoryLimit(24 << 20)
	var (
		minimized = flag.Bool("minimized", false, "Start minimized to the system tray")
		dataDir   = flag.String("data-dir", "", "Custom directory for widgets, scripts, and settings")
	)
	flag.Parse()

	if err := runPlatform(*minimized, *dataDir); err != nil {
		showFatalError("Scripted", fmt.Sprintf("Unable to start Scripted:\n\n%v", err))
		os.Exit(1)
	}
}
