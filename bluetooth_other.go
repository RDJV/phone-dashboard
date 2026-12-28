//go:build !windows

package main

// systemRadio is er nog niet voor Mac en Linux; daar werkt alleen USB.
func systemRadio() *btRadio { return nil }
