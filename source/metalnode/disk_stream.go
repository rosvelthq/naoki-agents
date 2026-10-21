package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

const (
	diskMaxBytes    int64 = 64 << 30
	diskMaxRootfs   int64 = 32 << 30
	diskMaxMetadata int64 = 1 << 20
	diskMaxFiles          = 1024
)

// A deliberately small file protocol, not an archive extractor: length-prefixed
// JSON header, exactly Size bytes, SHA256 trailer; an empty header ends the stream.
// There are no modes, links, directories, offsets, compression or guest paths.
type diskFrame struct {
	Name string `json:"name"`
	Size int64  `json:"size"`
}

type diskInput struct {
	diskFrame
	Open func() (io.ReadCloser, error)
}

func diskNameLimit(name string) int64 {
	switch name {
	case "rootfs.ext4":
		return diskMaxRootfs
	case "request.json", "layout/index.json", "layout/oci-layout":
		return diskMaxMetadata
	}
	if hexName, ok := strings.CutPrefix(name, "layout/blobs/sha256/"); ok && validDiskHash(hexName) {
		return diskMaxBytes
	}
	return 0
}

func validDiskHash(s string) bool {
	if len(s) != 64 || strings.ToLower(s) != s {
		return false
	}
	_, err := hex.DecodeString(s)
	return err == nil
}

func writeDiskHeader(w io.Writer, h diskFrame) error {
	raw, err := json.Marshal(h)
	if err != nil {
		return err
	}
	if err := binary.Write(w, binary.BigEndian, uint32(len(raw))); err != nil {
		return err
	}
	_, err = w.Write(raw)
	return err
}

func writeDiskStream(w io.Writer, inputs []diskInput) error {
	return writeDiskStreamContext(context.Background(), w, inputs)
}

func writeDiskStreamContext(ctx context.Context, w io.Writer, inputs []diskInput) error {
	var total int64
	seen := map[string]bool{}
	for _, f := range inputs {
		if seen[f.Name] || len(seen) >= diskMaxFiles || f.Size < 0 || diskNameLimit(f.Name) == 0 || f.Size > diskNameLimit(f.Name) || f.Size > diskMaxBytes-total {
			return fmt.Errorf("invalid disk input %q", f.Name)
		}
		seen[f.Name] = true
		total += f.Size
		if err := writeDiskHeader(w, f.diskFrame); err != nil {
			return err
		}
		r, err := f.Open()
		if err != nil {
			return err
		}
		stopClose := context.AfterFunc(ctx, func() { r.Close() })
		hash := sha256.New()
		_, err = io.CopyN(io.MultiWriter(w, hash), r, f.Size)
		if err == nil {
			var b [1]byte
			n, end := r.Read(b[:])
			if n != 0 || end != io.EOF {
				err = fmt.Errorf("disk input size changed")
			}
		}
		stopClose()
		closeErr := r.Close()
		if err != nil {
			return err
		}
		if closeErr != nil {
			return closeErr
		}
		if _, err := w.Write(hash.Sum(nil)); err != nil {
			return err
		}
	}
	return writeDiskHeader(w, diskFrame{})
}

func readDiskStream(r io.Reader, dir string, allowed func(string) bool) (map[string]int64, error) {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	seen := map[string]int64{}
	var total int64
	for {
		var size uint32
		if err := binary.Read(r, binary.BigEndian, &size); err != nil {
			return nil, err
		}
		if size == 0 || size > 4096 {
			return nil, fmt.Errorf("invalid disk frame header size")
		}
		raw := make([]byte, size)
		if _, err := io.ReadFull(r, raw); err != nil {
			return nil, err
		}
		var f diskFrame
		if err := json.Unmarshal(raw, &f); err != nil {
			return nil, err
		}
		if f.Name == "" && f.Size == 0 {
			var b [1]byte
			if n, err := r.Read(b[:]); n != 0 || err != io.EOF {
				return nil, fmt.Errorf("trailing disk stream data")
			}
			return seen, nil
		}
		_, duplicate := seen[f.Name]
		limit := diskNameLimit(f.Name)
		if duplicate || len(seen) >= diskMaxFiles || !allowed(f.Name) || limit == 0 || f.Size < 0 || f.Size > limit || f.Size > diskMaxBytes-total {
			return nil, fmt.Errorf("invalid disk frame %q", f.Name)
		}
		seen[f.Name] = f.Size
		total += f.Size
		if err := root.MkdirAll(filepath.Dir(f.Name), 0o700); err != nil {
			return nil, err
		}
		out, err := root.OpenFile(f.Name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
		if err != nil {
			return nil, err
		}
		hash := sha256.New()
		var sink io.Writer = out
		if f.Name == "rootfs.ext4" {
			sink = sparseDiskWriter{out}
		}
		_, err = io.CopyN(io.MultiWriter(sink, hash), r, f.Size)
		if err == nil && f.Name == "rootfs.ext4" {
			err = out.Truncate(f.Size)
		}
		closeErr := out.Close()
		if err != nil {
			return nil, err
		}
		if closeErr != nil {
			return nil, closeErr
		}
		var expected [sha256.Size]byte
		if _, err := io.ReadFull(r, expected[:]); err != nil {
			return nil, err
		}
		actual := hex.EncodeToString(hash.Sum(nil))
		if actual != hex.EncodeToString(expected[:]) {
			return nil, fmt.Errorf("disk stream checksum mismatch")
		}
		if strings.HasPrefix(f.Name, "layout/blobs/") && filepath.Base(f.Name) != actual {
			return nil, fmt.Errorf("OCI blob digest mismatch")
		}
	}
}

func diskFileInput(name, path string) (diskInput, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return diskInput{}, err
	}
	if !info.Mode().IsRegular() {
		return diskInput{}, fmt.Errorf("disk input is not regular: %s", name)
	}
	return diskInput{diskFrame{name, info.Size()}, func() (io.ReadCloser, error) { return os.Open(path) }}, nil
}

// Skip all-zero chunks without interpreting filesystem metadata. Logical size
// and the stream digest still include every byte; no guest offsets are accepted.
type sparseDiskWriter struct{ file *os.File }

func (w sparseDiskWriter) Write(p []byte) (int, error) {
	if bytes.Count(p, []byte{0}) == len(p) {
		_, err := w.file.Seek(int64(len(p)), io.SeekCurrent)
		if err != nil {
			return 0, err
		}
		return len(p), nil
	}
	return w.file.Write(p)
}
