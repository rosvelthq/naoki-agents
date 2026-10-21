package main

import (
	"errors"
	"fmt"
	"math"
	"os"
	"strconv"
	"strings"
	"syscall"
)

func hostRAMBytes() (uint64, error) {
	raw, err := os.ReadFile("/proc/meminfo")
	if err != nil {
		return 0, err
	}
	for _, line := range strings.Split(string(raw), "\n") {
		f := strings.Fields(line)
		if len(f) == 3 && f[0] == "MemTotal:" && f[2] == "kB" {
			n, err := strconv.ParseUint(f[1], 10, 64)
			return n * 1024, err
		}
	}
	return 0, fmt.Errorf("host RAM unavailable")
}

func dataFilesystem(path string) (nodeFilesystem, error) {
	var st syscall.Statfs_t
	if err := syscall.Statfs(path, &st); err != nil {
		return nodeFilesystem{}, err
	}
	return nodeFilesystem{uint64(st.Blocks) * uint64(st.Bsize), uint64(st.Bfree) * uint64(st.Bsize), uint64(st.Files), uint64(st.Ffree)}, nil
}

// Stat blocks are 512-byte units on both Linux and Darwin, independent of the
// filesystem block size. Never charge sparse holes as physical allocation.
func allocatedFileBytes(path string) (uint64, error) {
	info, err := os.Stat(path)
	if err != nil {
		return 0, err
	}
	st, ok := info.Sys().(*syscall.Stat_t)
	if !ok || st.Blocks < 0 || uint64(st.Blocks) > math.MaxUint64/512 {
		return 0, errors.New("allocated disk size unavailable")
	}
	return uint64(st.Blocks) * 512, nil
}
