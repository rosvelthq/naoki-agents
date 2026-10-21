package main

import (
	"encoding/binary"
	"fmt"
	"math"
	"os"
	"path/filepath"
)

type buildUsage struct{ bytes, files uint64 }

func (u buildUsage) check() error {
	if u.bytes > limitValue("NAOKI_NODE_BUILD_MAX_BYTES", 20<<30) {
		return fmt.Errorf("image build exceeds expanded byte limit")
	}
	if u.files > limitValue("NAOKI_NODE_BUILD_MAX_FILES", 2000000) {
		return fmt.Errorf("image build exceeds file limit")
	}
	return nil
}

// Read only the fixed ext4 superblock, never mount or parse directory trees on
// the host. This also works for disks produced by the isolated helper. The VM
// must be stopped (or the pristine template not yet booted) before measurement.
func ext4BuildUsage(path string) (buildUsage, error) {
	f, err := os.Open(path)
	if err != nil {
		return buildUsage{}, err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return buildUsage{}, err
	}
	var sb [1024]byte
	if _, err := f.ReadAt(sb[:], 1024); err != nil {
		return buildUsage{}, err
	}
	u32 := func(offset int) uint64 { return uint64(binary.LittleEndian.Uint32(sb[offset:])) }
	if binary.LittleEndian.Uint16(sb[56:]) != 0xef53 || u32(24) > 6 {
		return buildUsage{}, fmt.Errorf("invalid ext4 superblock")
	}
	blocks, free := u32(4), u32(12)
	if u32(96)&0x80 != 0 {
		blocks |= u32(336) << 32
		free |= u32(344) << 32
	}
	blockSize := uint64(1024) << u32(24)
	inodes, freeInodes := u32(0), u32(16)
	if blocks == 0 || free > blocks || freeInodes > inodes || blocks > math.MaxUint64/blockSize || blocks*blockSize > uint64(info.Size()) {
		return buildUsage{}, fmt.Errorf("invalid ext4 usage counters")
	}
	return buildUsage{(blocks - free) * blockSize, inodes - freeInodes}, nil
}

func checkBuildDisks(paths ...string) error {
	var total buildUsage
	for _, path := range paths {
		usage, err := ext4BuildUsage(path)
		if err != nil {
			return fmt.Errorf("measure build disk: %w", err)
		}
		total.bytes = addResource(total.bytes, usage.bytes)
		total.files = addResource(total.files, usage.files)
	}
	return total.check()
}

func buildVMDisks(v *vm) ([]string, error) {
	paths := []string{v.rootfs}
	entries, err := filepath.Glob(filepath.Join(v.vmDir, "ephemeral-*.ext4"))
	if err != nil {
		return nil, err
	}
	return append(paths, entries...), nil
}
