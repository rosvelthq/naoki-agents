//go:build windows

package main

import "os/exec"

func configureExecCancel(_ *exec.Cmd) {}
