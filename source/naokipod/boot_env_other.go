//go:build !linux

package main

import "errors"

func prepareBootEnvDir(string) error {
	return errors.New("boot environment tmpfs requires Linux")
}
