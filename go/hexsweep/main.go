package main

import (
	"flag"
	"fmt"
	"os"
)

func main() {
	dataDir := flag.String("data-dir", "", "Custom directory for settings and statistics")
	flag.Parse()

	if err := runPlatform(*dataDir); err != nil {
		showFatalError("Hexsweep", fmt.Sprintf("Unable to start Hexsweep:\n\n%v", err))
		os.Exit(1)
	}
}
