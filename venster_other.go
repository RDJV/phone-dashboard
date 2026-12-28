//go:build !windows && !darwin

package main

// Op Linux toont de browser de schermen; Windows en de Mac hebben eigen vensters.
func newWindows(string) showFunc { return nil }
func runWindow([]string)         {}
func allowForeground()           {}

// onMainThread is er voor de Mac, waar vensters en Bluetooth op de hoofdthread horen.
func onMainThread(run func()) { run() }
