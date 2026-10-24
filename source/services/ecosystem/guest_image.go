package ecosystem

import (
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"strings"
	"unicode"
)

const GuestImportPort = 10001
const GuestImportRev = 2
const GuestImageMaxBytes int64 = 32 << 30
const GuestImageMaxFiles = 1_000_000
const GuestImageHeaderBytes = 1 << 20

// A uint32 big-endian JSON length, JSON, then exactly Size opaque bytes for a
// layer. End, import-done and photo-taken records have no body.
type GuestImageRecord struct {
	Type      string `json:"type,omitempty"`
	Reason    string `json:"reason,omitempty"`
	MediaType string `json:"mediaType,omitempty"`
	Digest    string `json:"digest,omitempty"`
	Size      int64  `json:"size,omitempty"`
	DiffID    string `json:"diffID,omitempty"`
	Bytes     int64  `json:"bytes,omitempty"`
	Files     int64  `json:"files,omitempty"`
}

func WriteGuestImageRecord(w io.Writer, record GuestImageRecord) error {
	raw, err := json.Marshal(record)
	if err != nil {
		return err
	}
	if len(raw) > 4096 {
		return fmt.Errorf("image frame too large")
	}
	if err := binary.Write(w, binary.BigEndian, uint32(len(raw))); err != nil {
		return err
	}
	n, err := w.Write(raw)
	if err == nil && n != len(raw) {
		return io.ErrShortWrite
	}
	return err
}

func ReadGuestImageRecord(r io.Reader) (GuestImageRecord, error) {
	var record GuestImageRecord
	var size uint32
	if err := binary.Read(r, binary.BigEndian, &size); err != nil {
		return record, err
	}
	if size == 0 || size > 4096 {
		return record, fmt.Errorf("invalid image frame size")
	}
	raw := make([]byte, size)
	if _, err := io.ReadFull(r, raw); err != nil {
		return record, err
	}
	err := json.Unmarshal(raw, &record)
	return record, err
}

// Guest error text is diagnostic data, never a trusted host message.
func GuestImageErrorReason(reason string) string {
	var out strings.Builder
	for _, r := range reason {
		if !unicode.IsPrint(r) {
			continue
		}
		if out.Len()+len(string(r)) > 512 {
			break
		}
		out.WriteRune(r)
	}
	return out.String()
}
