//go:build !linux

package main

// Readoption is Linux-only; non-Linux tests inject their process handles.
func waitPinnedExit(processHandle) error { return nil }
