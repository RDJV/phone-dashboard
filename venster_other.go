//go:build !windows

package main

// Op Mac en Linux toont de browser de schermen; alleen Windows heeft eigen vensters.
func newWindows(string) showFunc { return nil }
func runWindow([]string)         {}
func allowForeground()           {}
