package main

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// Exercise only the newc encoder, never the Linux build script or mke2fs.
func TestGuestInitramfsArchiveDeterministic(t *testing.T) {
	python, err := exec.LookPath("python3")
	if err != nil {
		t.Skip("python3 unavailable")
	}
	script, err := os.ReadFile("rootfs/build-initramfs.sh")
	if err != nil {
		t.Fatal(err)
	}
	_, code, ok := strings.Cut(string(script), "<<'PY'\n")
	if !ok {
		t.Fatal("newc encoder missing")
	}
	code, _, ok = strings.Cut(code, "\nPY")
	if !ok {
		t.Fatal("newc encoder terminator missing")
	}
	input := t.TempDir()
	binary, seed := filepath.Join(input, "nkpod"), filepath.Join(input, "seed.gz")
	writeTestFile(t, binary, "static binary fixture", 0700)
	writeTestFile(t, seed, "compressed seed fixture", 0600)
	var previous []byte
	for range 2 {
		output := t.TempDir()
		cmd := exec.Command(python, "-", binary, seed, output, "amd64")
		cmd.Stdin = strings.NewReader(code)
		if raw, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("encoder: %v %s", err, raw)
		}
		files, err := filepath.Glob(filepath.Join(output, "*.cpio"))
		if err != nil || len(files) != 1 {
			t.Fatal(files, err)
		}
		raw, err := os.ReadFile(files[0])
		if err != nil {
			t.Fatal(err)
		}
		if len(raw)%512 != 0 {
			t.Fatal("archive padding")
		}
		digest := fmt.Sprintf("%x", sha256.Sum256(raw))
		if filepath.Base(files[0]) != "naoki-initramfs-amd64-"+digest[:12]+".cpio" {
			t.Fatal(files[0])
		}
		if previous != nil && !bytes.Equal(previous, raw) {
			t.Fatal("archive is nondeterministic")
		}
		previous = raw
		names := []string{}
		for offset := 0; ; {
			if offset+110 > len(raw) || string(raw[offset:offset+6]) != "070701" {
				t.Fatal("invalid newc header")
			}
			fields := make([]uint64, 13)
			for i := range fields {
				value, err := strconv.ParseUint(string(raw[offset+6+i*8:offset+14+i*8]), 16, 32)
				if err != nil {
					t.Fatal(err)
				}
				fields[i] = value
			}
			if fields[2] != 0 || fields[3] != 0 || fields[5] != 0 {
				t.Fatal("noncanonical owner/mtime")
			}
			start := offset + 110
			end := start + int(fields[11])
			if end > len(raw) || raw[end-1] != 0 {
				t.Fatal("invalid filename")
			}
			name := string(raw[start : end-1])
			names = append(names, name)
			offset = (end + 3) &^ 3
			size := int(fields[6])
			if offset+size > len(raw) {
				t.Fatal("invalid content size")
			}
			switch name {
			case "init":
				if fields[1] != 0100755 || string(raw[offset:offset+size]) != "static binary fixture" {
					t.Fatal("bad init entry")
				}
			case "seed-ext4.gz":
				if fields[1] != 0100444 || string(raw[offset:offset+size]) != "compressed seed fixture" {
					t.Fatal("bad seed entry")
				}
			case "TRAILER!!!":
				if size != 0 {
					t.Fatal("trailer content")
				}
			default:
				t.Fatal("unexpected archive entry", name)
			}
			offset = (offset + size + 3) &^ 3
			if name == "TRAILER!!!" {
				break
			}
		}
		if strings.Join(names, ",") != "init,seed-ext4.gz,TRAILER!!!" {
			t.Fatal(names)
		}
	}
}
