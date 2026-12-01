//go:build !windows

package main

func collectRawSystemSample() rawSystemSample {
	return rawSystemSample{
		OSName:    "Desktop",
		DiskDrive: "/",
	}
}
