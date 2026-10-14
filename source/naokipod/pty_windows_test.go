//go:build windows

package main

import (
	"errors"
	"testing"
)

func TestResolveWindowsShell(t *testing.T) {
	tests := []struct {
		name    string
		env     map[string]string
		paths   map[string]string
		want    detectedShell
		wantErr bool
	}{
		{name: "NAOKI_SHELL wins", env: map[string]string{"NAOKI_SHELL": `C:\tools\nu.exe`, "ComSpec": `C:\cmd.exe`}, paths: map[string]string{`C:\tools\nu.exe`: `C:\tools\nu.exe`}, want: detectedShell{Path: `C:\tools\nu.exe`, Why: "set by NAOKI_SHELL"}},
		{name: "unknown NAOKI_SHELL rejected", env: map[string]string{"NAOKI_SHELL": `C:\Python\python.exe`}, wantErr: true},
		{name: "pwsh preferred", paths: map[string]string{"pwsh.exe": `C:\pwsh.exe`, "cmd.exe": `C:\cmd.exe`}, want: detectedShell{Path: `C:\pwsh.exe`, Why: "pwsh fallback"}},
		{name: "powershell fallback", paths: map[string]string{"powershell.exe": `C:\powershell.exe`}, want: detectedShell{Path: `C:\powershell.exe`, Why: "powershell fallback"}},
		{name: "ComSpec before cmd", env: map[string]string{"ComSpec": `C:\Windows\System32\cmd.exe`}, paths: map[string]string{`C:\Windows\System32\cmd.exe`: `C:\Windows\System32\cmd.exe`, "cmd.exe": `C:\cmd.exe`}, want: detectedShell{Path: `C:\Windows\System32\cmd.exe`, Why: "set by %ComSpec%"}},
		{name: "unknown ComSpec falls back", env: map[string]string{"ComSpec": `C:\other.exe`}, paths: map[string]string{"cmd.exe": `C:\cmd.exe`}, want: detectedShell{Path: `C:\cmd.exe`, Why: "cmd fallback"}},
		{name: "cmd fallback", paths: map[string]string{"cmd.exe": `C:\cmd.exe`}, want: detectedShell{Path: `C:\cmd.exe`, Why: "cmd fallback"}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got, err := resolveWindowsShell(func(key string) string { return test.env[key] }, func(name string) (string, error) {
				if path := test.paths[name]; path != "" {
					return path, nil
				}
				return "", errors.New("not found")
			})
			if test.wantErr {
				if err == nil {
					t.Fatal("expected an error")
				}
				return
			}
			if err != nil || got != test.want {
				t.Fatalf("resolveWindowsShell() = %+v, %v; want %+v", got, err, test.want)
			}
		})
	}
}
