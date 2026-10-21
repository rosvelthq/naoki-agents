package main

import (
	"encoding/binary"
	"os"
	"path/filepath"
	"testing"
)

func testExt4(t *testing.T, path string, blocks, free, files, freeFiles uint32) {
	t.Helper()
	var sb [2048]byte
	binary.LittleEndian.PutUint32(sb[1024:], files)
	binary.LittleEndian.PutUint32(sb[1028:], blocks)
	binary.LittleEndian.PutUint32(sb[1036:], free)
	binary.LittleEndian.PutUint32(sb[1040:], freeFiles)
	binary.LittleEndian.PutUint16(sb[1080:], 0xef53)
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, sb[:], 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Truncate(path, int64(blocks)*1024); err != nil {
		t.Fatal(err)
	}
}

func TestBuildCapsIncludeExtractionAndBuildDisks(t *testing.T) {
	isolateLimits(t)
	dir := t.TempDir()
	template := filepath.Join(dir, "template.ext4")
	root := filepath.Join(dir, "rootfs.ext4")
	ephemeral := filepath.Join(dir, "ephemeral-0.ext4")
	testExt4(t, template, 100, 60, 100, 80)
	testExt4(t, root, 100, 40, 100, 70)
	testExt4(t, ephemeral, 100, 90, 100, 90)
	t.Setenv("NAOKI_NODE_BUILD_MAX_BYTES", "71680") // 70 KiB, inclusive
	t.Setenv("NAOKI_NODE_BUILD_MAX_FILES", "40")
	if err := checkBuildDisks(template); err != nil {
		t.Fatal(err)
	}
	disks, err := buildVMDisks(&vm{vmDir: dir, rootfs: root})
	if err != nil {
		t.Fatal(err)
	}
	if err := checkBuildDisks(disks...); err != nil {
		t.Fatal(err)
	}
	t.Setenv("NAOKI_NODE_BUILD_MAX_BYTES", "71679")
	if err := checkBuildDisks(disks...); err == nil {
		t.Fatal("BUILD output bypassed total bytes")
	}
	t.Setenv("NAOKI_NODE_BUILD_MAX_BYTES", "999999")
	t.Setenv("NAOKI_NODE_BUILD_MAX_FILES", "39")
	if err := checkBuildDisks(disks...); err == nil {
		t.Fatal("BUILD output bypassed total inodes")
	}
	t.Setenv("NAOKI_NODE_BUILD_MAX_FILES", "19")
	if err := checkBuildDisks(template); err == nil {
		t.Fatal("OCI extraction bypassed file cap")
	}
}

func TestBuildUsageRejectsInvalidCountersAndSupports64Bit(t *testing.T) {
	path := filepath.Join(t.TempDir(), "rootfs.ext4")
	testExt4(t, path, 100, 60, 100, 80)
	usage, err := ext4BuildUsage(path)
	if err != nil || usage.bytes != 40*1024 || usage.files != 20 {
		t.Fatalf("usage=%+v %v", usage, err)
	}
	f, err := os.OpenFile(path, os.O_RDWR, 0600)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	// 64-bit ext4 with 2^32+100 total blocks and 2^32+60 free.
	var flag [4]byte
	binary.LittleEndian.PutUint32(flag[:], 0x80)
	if _, err := f.WriteAt(flag[:], 1024+96); err != nil {
		t.Fatal(err)
	}
	var high [4]byte
	binary.LittleEndian.PutUint32(high[:], 1)
	for _, offset := range []int64{336, 344} {
		if _, err := f.WriteAt(high[:], 1024+offset); err != nil {
			t.Fatal(err)
		}
	}
	if err := f.Truncate((1<<32 + 100) * 1024); err != nil {
		t.Fatal(err)
	}
	usage, err = ext4BuildUsage(path)
	if err != nil || usage.bytes != 40*1024 {
		t.Fatalf("64bit usage=%+v %v", usage, err)
	}
	if _, err := f.WriteAt([]byte{0, 0}, 1024+56); err != nil {
		t.Fatal(err)
	}
	if _, err := ext4BuildUsage(path); err == nil {
		t.Fatal("invalid ext4 accepted")
	}
	if err := os.Truncate(path, 10); err != nil {
		t.Fatal(err)
	}
	if _, err := ext4BuildUsage(path); err == nil {
		t.Fatal("truncated disk accepted")
	}
	testExt4(t, path, 100, 101, 100, 80)
	if _, err := ext4BuildUsage(path); err == nil {
		t.Fatal("underflow accepted")
	}
}
