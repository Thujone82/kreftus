package main

import (
	"flag"
	"fmt"
	"os"
)

func main() {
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
