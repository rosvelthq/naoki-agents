package ecosystem

import (
	"bytes"
	"encoding/binary"
	"io"
	"reflect"
	"strings"
	"testing"
	"unicode/utf8"
)

func TestGuestImageFraming(t *testing.T) {
	record := GuestImageRecord{Type: "layer", MediaType: "test", Digest: "sha256:digest", Size: 3, DiffID: "sha256:diff"}
	var wire bytes.Buffer
	if err := WriteGuestImageRecord(&wire, record); err != nil {
		t.Fatal(err)
	}
	wire.WriteString("abc")
	if err := WriteGuestImageRecord(&wire, GuestImageRecord{Type: "end"}); err != nil {
		t.Fatal(err)
	}
	got, err := ReadGuestImageRecord(&wire)
	if err != nil || !reflect.DeepEqual(got, record) {
		t.Fatal(got, err)
	}
	body := make([]byte, 3)
	if _, err := io.ReadFull(&wire, body); err != nil || string(body) != "abc" {
		t.Fatal(string(body), err)
	}
	got, err = ReadGuestImageRecord(&wire)
	if err != nil || got.Type != "end" {
		t.Fatal(got, err)
	}
	for _, size := range []uint32{0, 4097} {
		var invalid bytes.Buffer
		binary.Write(&invalid, binary.BigEndian, size)
		if _, err := ReadGuestImageRecord(&invalid); err == nil {
			t.Fatal("unbounded header", size)
		}
	}
	var truncated bytes.Buffer
	binary.Write(&truncated, binary.BigEndian, uint32(20))
	truncated.WriteString("{}")
	if _, err := ReadGuestImageRecord(&truncated); err == nil {
		t.Fatal("truncated header accepted")
	}
}

func TestGuestImageErrorReason(t *testing.T) {
	raw := strings.Repeat("bad\x1b\n\t\x00\u202eé", 200)
	reason := GuestImageErrorReason(raw)
	if len(reason) > 512 || !utf8.ValidString(reason) || strings.ContainsAny(reason, "\x1b\n\t\x00\u202e") {
		t.Fatalf("unsafe reason %q", reason)
	}
	var wire bytes.Buffer
	if err := WriteGuestImageRecord(&wire, GuestImageRecord{Type: "error", Reason: reason}); err != nil {
		t.Fatal(err)
	}
	got, err := ReadGuestImageRecord(&wire)
	if err != nil || got.Type != "error" || got.Reason != reason {
		t.Fatal(got, err)
	}
}
