//go:build !windows && !darwin

package main

// systemRadio is er nog niet voor Linux; daar werkt alleen USB.
func systemRadio() *btRadio { return nil }
