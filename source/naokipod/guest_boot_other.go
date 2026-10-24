//go:build !linux

package main

import "fmt"

func runGuestMode(mode string) error { return fmt.Errorf("%s mode requires Linux", mode) }
func trustedInitAgent() bool         { return false }
