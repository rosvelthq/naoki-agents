package main

import (
	"bytes"
	"compress/gzip"
	"fmt"
	"io"
	"sort"
	"strings"

	"naokiagents/services/ecosystem"
)

const seedSize = 64 << 20
const workloadPath = "/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin"

type initStep struct{ Kind, Device, Target string }

func planGuestInit(cmdline string) ([]initStep, error) {
	var descriptor, mode string
	var modeSeen, disksSeen bool
	for _, arg := range strings.Fields(cmdline) {
		if strings.HasPrefix(arg, "naoki.mode=") {
			if modeSeen {
				return nil, fmt.Errorf("duplicate mode")
			}
			modeSeen = true
			mode = strings.TrimPrefix(arg, "naoki.mode=")
		}
		if strings.HasPrefix(arg, "naoki.disks=") {
			if disksSeen {
				return nil, fmt.Errorf("duplicate descriptor")
			}
			disksSeen = true
			descriptor = strings.TrimPrefix(arg, "naoki.disks=")
		}
	}
	if mode != "boot" {
		return nil, fmt.Errorf("unsupported init mode")
	}
	disks, err := ecosystem.ParseBootDisks(descriptor)
	if err != nil {
		return nil, err
	}
	steps := []initStep{{Kind: "mount", Device: "/dev/vda", Target: "/newroot"}, {Kind: "grow", Device: "/dev/vda", Target: "/newroot"}}
	if disks[0].Overlay {
		steps = []initStep{
			{Kind: "lower", Device: "/dev/vda", Target: "/lower"},
			{Kind: "seed", Device: "/dev/vdb"},
			{Kind: "mount", Device: "/dev/vdb", Target: "/upper"},
			{Kind: "grow", Device: "/dev/vdb", Target: "/upper"},
			{Kind: "empty", Target: "/upper"},
			{Kind: "overlay", Target: "/newroot"},
		}
	}
	if disks[0].Import {
		steps = append([]initStep{{Kind: "seed", Device: "/dev/vda"}}, steps...)
		steps = append(steps, initStep{Kind: "empty", Target: "/newroot"}, initStep{Kind: "import", Device: "/dev/vda", Target: "/newroot"}, initStep{Kind: "grow", Device: "/dev/vda", Target: "/newroot"})
	}
	for _, disk := range disks[1:] {
		if disk.Upper {
			continue
		}
		dev, dest := "/dev/"+disk.Device, "/newroot"+disk.Path
		if disk.New {
			steps = append(steps, initStep{Kind: "seed", Device: dev})
		}
		steps = append(steps, initStep{Kind: "mount", Device: dev, Target: dest}, initStep{Kind: "grow", Device: dev, Target: dest})
		if disk.New {
			steps = append(steps, initStep{Kind: "empty", Target: dest})
		}
	}
	return append(steps, initStep{Kind: "trusted", Target: "/newroot/.naoki"}, initStep{Kind: "switch", Target: "/newroot"}), nil
}

// The filesystem block size comes from statfs after mounting, not a host parser.
func resizeTarget(deviceBytes, blockSize uint64) (uint64, error) {
	if blockSize < 1024 || blockSize > 65536 || blockSize&(blockSize-1) != 0 || deviceBytes < seedSize || deviceBytes%blockSize != 0 {
		return 0, fmt.Errorf("invalid ext4 resize geometry")
	}
	return deviceBytes / blockSize, nil
}

type initOperations interface{ Apply(initStep) error }

func executeGuestInit(steps []initStep, ops initOperations) error {
	for _, step := range steps {
		if err := ops.Apply(step); err != nil {
			return fmt.Errorf("init %s %s: %w", step.Kind, step.Device, err)
		}
	}
	return nil
}

// Only new, zero-filled devices may receive the seed. Seek across zero blocks
// so the backing file remains sparse; cap expansion even for a damaged artifact.
func writeSparseSeed(dst io.WriteSeeker, compressed io.Reader) error {
	reader, err := gzip.NewReader(compressed)
	if err != nil {
		return err
	}
	defer reader.Close()
	var buf [4096]byte
	var total int64
	var zero [4096]byte
	for {
		n, err := io.ReadFull(reader, buf[:])
		if err == io.EOF {
			break
		}
		if err != nil {
			return fmt.Errorf("seed read: %w", err)
		}
		total += int64(n)
		if total > seedSize {
			return fmt.Errorf("seed exceeds 64 MiB")
		}
		if bytes.Equal(buf[:], zero[:]) {
			if _, err := dst.Seek(int64(n), io.SeekCurrent); err != nil {
				return err
			}
		} else if n, err := dst.Write(buf[:]); err != nil {
			return err
		} else if n != len(buf) {
			return io.ErrShortWrite
		}
	}
	if total != seedSize {
		return fmt.Errorf("seed must be exactly 64 MiB")
	}
	return nil
}

func workloadCommand(spec ecosystem.OCIStartSpec, runtime map[string]string) (argv, env []string, dir string, err error) {
	argv = append(append([]string{}, spec.Entrypoint...), spec.Cmd...)
	values := map[string]string{"PATH": workloadPath}
	for _, entry := range spec.Env {
		key, value, found := strings.Cut(entry, "=")
		if !found {
			value = entry
		} // Bash ${ev#*=} leaves strings without '=' unchanged.
		if ecosystem.ValidEnvName(key) {
			values[key] = value
		}
	}
	for key, value := range runtime {
		if !ecosystem.ValidEnvName(key) {
			return nil, nil, "", fmt.Errorf("invalid runtime env name")
		}
		values[key] = value
	}
	keys := make([]string, 0, len(values))
	for key := range values {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	for _, key := range keys {
		env = append(env, key+"="+values[key])
	}
	dir = spec.WorkingDir
	if dir == "" {
		dir = "/"
	}
	for _, value := range append(append(append([]string{}, argv...), env...), dir) {
		if strings.ContainsRune(value, 0) {
			return nil, nil, "", fmt.Errorf("NUL in OCI start spec")
		}
	}
	return argv, env, dir, nil
}
