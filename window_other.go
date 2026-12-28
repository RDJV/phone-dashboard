//go:build !windows && !darwin

package main

// On Linux the browser shows the screens; Windows and the Mac have windows of our own.
func newWindows(string) showFunc { return nil }
func runWindow([]string)         {}
func allowForeground()           {}

// onMainThread exists for the Mac, where windows and Bluetooth belong on the main thread.
func onMainThread(run func()) { run() }
