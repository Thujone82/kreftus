//go:build !windows

package main

func startScriptsWatcher(dir string, onChanged func(changedNames []string)) func() {
	return func() {}
}
