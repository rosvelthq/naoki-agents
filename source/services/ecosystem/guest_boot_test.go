package ecosystem

import (
	"encoding/base64"
	"reflect"
	"testing"
)

func TestOverlayBootDisks(t *testing.T) {
	root := BootDisk{Device: "vda", Path: "/", Overlay: true}
	upper := BootDisk{Device: "vdb", New: true, Upper: true}
	for _, tt := range []struct {
		name  string
		disks []BootDisk
		valid bool
	}{
		{"old root", []BootDisk{{Device: "vda", Path: "/"}}, true},
		{"old import", []BootDisk{{Device: "vda", Path: "/", Import: true}}, true},
		{"overlay", []BootDisk{root, upper}, true},
		{"overlay work", []BootDisk{root, upper, {Device: "vdc", Path: "/data", New: true}}, true},
		{"missing upper", []BootDisk{root}, false},
		{"work instead of upper", []BootDisk{root, {Device: "vdb", Path: "/data", New: true}}, false},
		{"upper without overlay", []BootDisk{{Device: "vda", Path: "/"}, upper}, false},
		{"upper not new", []BootDisk{root, {Device: "vdb", Upper: true}}, false},
		{"upper path", []BootDisk{root, {Device: "vdb", Path: "/upper", New: true, Upper: true}}, false},
		{"upper not vdb", []BootDisk{root, {Device: "vdc", New: true, Upper: true}}, false},
		{"upper after work", []BootDisk{root, {Device: "vdb", Path: "/data"}, {Device: "vdc", New: true, Upper: true}}, false},
		{"two uppers", []BootDisk{root, upper, {Device: "vdc", New: true, Upper: true}}, false},
		{"root upper", []BootDisk{{Device: "vda", Path: "/", Upper: true}}, false},
		{"root new", []BootDisk{{Device: "vda", Path: "/", Overlay: true, New: true}, upper}, false},
		{"overlay import", []BootDisk{{Device: "vda", Path: "/", Overlay: true, Import: true}, upper}, false},
		{"upper import", []BootDisk{root, {Device: "vdb", Upper: true, New: true, Import: true}}, false},
		{"upper overlay", []BootDisk{root, {Device: "vdb", Upper: true, New: true, Overlay: true}}, false},
		{"work overlay", []BootDisk{{Device: "vda", Path: "/"}, {Device: "vdb", Path: "/data", Overlay: true}}, false},
		{"overlapping work", []BootDisk{root, upper, {Device: "vdc", Path: "/data"}, {Device: "vdd", Path: "/data/sub"}}, false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if err := ValidateBootDisks(tt.disks); (err == nil) != tt.valid {
				t.Fatalf("validation: %v", err)
			}
			encoded, err := EncodeBootDisks(tt.disks)
			if (err == nil) != tt.valid {
				t.Fatalf("encode: %v", err)
			}
			if !tt.valid {
				return
			}
			got, err := ParseBootDisks(encoded)
			if err != nil || !reflect.DeepEqual(got, tt.disks) {
				t.Fatalf("roundtrip: %+v %v", got, err)
			}
		})
	}
	for _, raw := range []string{
		`[{"device":"vda","path":"/","overlay":true,"unknown":true},{"device":"vdb","path":"","new":true,"upper":true}]`,
		`[{"device":"vda","path":"/","overlay":false}]`,
		`[{"device":"vda","path":"/","overlay":true},{"device":"vdb","new":true,"upper":true}]`,
		`[{"device":"vda","path":"/","overlay":true,"overlay":true},{"device":"vdb","path":"","new":true,"upper":true}]`,
	} {
		if _, err := ParseBootDisks(base64.RawURLEncoding.EncodeToString([]byte(raw))); err == nil {
			t.Fatalf("accepted noncanonical/unknown fields: %s", raw)
		}
	}
	old := `[{"device":"vda","path":"/"},{"device":"vdb","path":"/data","new":true}]`
	if _, err := ParseBootDisks(base64.RawURLEncoding.EncodeToString([]byte(old))); err != nil {
		t.Fatal(err)
	}
}
