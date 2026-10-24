package ecosystem

import (
	"bytes"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"path"
	"reflect"
	"runtime"
	"strings"
	"testing"
	"time"
	"unicode"
	"unicode/utf8"
)

// TotalAlloc measures cumulative allocation, including garbage collected during
// the call. Fuzz workers execute inputs serially; do not use t.Parallel here.
func guestFuzzBudget(t *testing.T) func() {
	t.Helper()
	var before runtime.MemStats
	runtime.ReadMemStats(&before)
	start := time.Now()
	watchdog := time.AfterFunc(2*time.Second, func() { panic("fuzz input exceeded 2 seconds") })
	return func() {
		watchdog.Stop()
		var after runtime.MemStats
		runtime.ReadMemStats(&after)
		if elapsed := time.Since(start); elapsed > 2*time.Second {
			t.Errorf("input took %s, limit 2s", elapsed)
		}
		if allocated := after.TotalAlloc - before.TotalAlloc; allocated > 64<<20 {
			t.Errorf("input allocated %d bytes, limit %d", allocated, 64<<20)
		}
	}
}

func FuzzGuestImageRecord(f *testing.F) {
	frame := func(size uint32, raw string) []byte {
		wire := make([]byte, 4, 4+len(raw))
		binary.BigEndian.PutUint32(wire, size)
		return append(wire, raw...)
	}
	for _, size := range []uint32{0, 4096, 4097, 0xffffffff} {
		f.Add(frame(size, "{}"))
	}
	f.Add(frame(4096, "{}"+strings.Repeat(" ", 4094)))
	f.Add(frame(4097, "{}"+strings.Repeat(" ", 4095)))
	for _, raw := range []string{`{"type":"layer","mediaType":"test","digest":"sha256:digest","size":3,"diffID":"sha256:diff"}`, `{"type":"end"}`, `{"type":"error","reason":"bad\u001b\n\t\u0000\u202eé"}`, `null`, `[]`, `{"size":9223372036854775808}`} {
		f.Add(append(frame(uint32(len(raw)), raw), []byte("body")...))
	}
	f.Add(frame(20, "{}"))
	f.Add([]byte{0, 0, 0})
	f.Add([]byte{})
	f.Add([]byte(strings.Repeat("bad\x1b\n\t\x00\u202eé", 200)))
	f.Fuzz(func(t *testing.T, data []byte) {
		defer guestFuzzBudget(t)()
		r := bytes.NewReader(data)
		record, err := ReadGuestImageRecord(r)
		if err == nil {
			if len(data) < 4 {
				t.Fatal("accepted missing length")
			}
			size := binary.BigEndian.Uint32(data)
			if size == 0 || size > 4096 || uint64(size)+4 > uint64(len(data)) {
				t.Fatalf("accepted frame length %d", size)
			}
			if r.Len() != len(data)-4-int(size) {
				t.Fatal("reader consumed optional body")
			}
		}
		for _, raw := range []string{string(data), record.Reason} {
			reason := GuestImageErrorReason(raw)
			if len(reason) > 512 || !utf8.ValidString(reason) {
				t.Fatalf("invalid reason: %q", reason)
			}
			for _, r := range reason {
				if !unicode.IsPrint(r) {
					t.Fatalf("nonprintable reason: %q", reason)
				}
			}
		}
	})
}

func FuzzBootDisks(f *testing.F) {
	for _, disks := range [][]BootDisk{
		{{Device: "vda", Path: "/"}},
		{{Device: "vda", Path: "/", Overlay: true}, {Device: "vdb", New: true, Upper: true}, {Device: "vdc", Path: "/data", New: true}},
		{{Device: "vda", Path: "/", Import: true}, {Device: "vdb", Path: "/work space:semicolon;colon:", New: true}, {Device: "vdc", Path: "/cache"}},
	} {
		encoded, err := EncodeBootDisks(disks)
		if err != nil {
			f.Fatal(err)
		}
		f.Add(encoded)
		raw, err := json.Marshal(disks)
		if err != nil {
			f.Fatal(err)
		}
		f.Add(string(raw))
	}
	for _, raw := range []string{`[]`, `null`, `[{"device":"vda","path":"/","unexpected":true}]`, `[{"device":"vda","path":"/"}] {}`, `[{"device":"vda","path":"/"},{"device":"vdb","path":"/a/../b"}]`} {
		f.Add(base64.RawURLEncoding.EncodeToString([]byte(raw)))
	}
	for _, value := range []string{"", "%%%", "=", strings.Repeat("A", 2048), strings.Repeat("A", 2049), "\x00"} {
		f.Add(value)
	}
	f.Fuzz(func(t *testing.T, encoded string) {
		defer guestFuzzBudget(t)()
		// Mutate decoded descriptors as well as their base64 wire encoding.
		if strings.HasPrefix(encoded, "[") {
			var disks []BootDisk
			if json.Unmarshal([]byte(encoded), &disks) != nil {
				return
			}
			var err error
			encoded, err = EncodeBootDisks(disks)
			if err != nil {
				return
			}
		}
		disks, err := ParseBootDisks(encoded)
		if err != nil {
			return
		}
		if len(disks) < 1 || len(disks) > 26 || len(encoded) > 2048 {
			t.Fatal("disk count or encoding limit exceeded")
		}
		if disks[0].Overlay && (disks[0].Import || len(disks) < 2 || !disks[1].Upper) {
			t.Fatal("invalid overlay root")
		}
		for i, disk := range disks {
			if disk.Device != "vd"+string(rune('a'+i)) {
				t.Fatalf("invalid device %q", disk.Device)
			}
			if disk.Upper {
				if i != 1 || !disks[0].Overlay || !disk.New || disk.Path != "" || disk.Import || disk.Overlay {
					t.Fatal("invalid upper disk")
				}
				continue
			}
			if !strings.HasPrefix(disk.Path, "/") || path.Clean(disk.Path) != disk.Path || strings.ContainsAny(disk.Path, "\x00\r\n") {
				t.Fatalf("unsafe path %q", disk.Path)
			}
			if i == 0 {
				if disk.Path != "/" || disk.New {
					t.Fatal("invalid root disk")
				}
				continue
			}
			if disk.Import || disk.Overlay {
				t.Fatal("work disk imports")
			}
			for _, reserved := range []string{"/", "/.naoki", "/proc", "/sys", "/dev", "/run", "/tmp", "/var/tmp"} {
				if disk.Path == reserved || strings.HasPrefix(disk.Path, reserved+"/") {
					t.Fatalf("reserved mount %q", disk.Path)
				}
			}
			for _, previous := range disks[1:i] {
				if previous.Upper {
					continue
				}
				if disk.Path == previous.Path || strings.HasPrefix(disk.Path, previous.Path+"/") || strings.HasPrefix(previous.Path, disk.Path+"/") {
					t.Fatal("overlapping mounts")
				}
			}
		}
		raw, err := json.Marshal(disks)
		if err != nil || base64.RawURLEncoding.EncodeToString(raw) != encoded {
			t.Fatal("accepted noncanonical encoding")
		}
		again, err := EncodeBootDisks(disks)
		if err != nil || again != encoded {
			t.Fatal("encoding round trip failed")
		}
		parsed, err := ParseBootDisks(again)
		if err != nil || !reflect.DeepEqual(disks, parsed) {
			t.Fatal("disk round trip failed")
		}
	})
}
