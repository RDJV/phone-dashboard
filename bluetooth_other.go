//go:build !windows && !darwin

package main

// systemRadio does not exist for Linux yet; there only USB works.
func systemRadio() *btRadio { return nil }
