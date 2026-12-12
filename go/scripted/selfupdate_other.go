//go:build !windows

package main

import "errors"

func performSelfUpdate(ctrl *AppController) (string, error) {
	return "", errors.New("self-update is only supported on Windows")
}
