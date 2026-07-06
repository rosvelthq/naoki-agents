package storageobject

import (
	"bytes"
	"errors"
	"testing"
)

func TestValidateImageUpload(t *testing.T) {
	cases := []struct {
		name        string
		contentType string
		size        int64
		wantErr     error
	}{
		{"jpeg ok", "image/jpeg", 1024, nil},
		{"png ok", "image/png", MaxImageSizeBytes, nil},
		{"webp ok", "image/webp", 1, nil},
		{"content type with params ok", "image/jpeg; charset=binary", 10, nil},
		{"uppercase content type ok", "IMAGE/PNG", 10, nil},
		{"empty content", "image/png", 0, ErrEmptyContent},
		{"negative size", "image/png", -1, ErrEmptyContent},
		{"gif rejected", "image/gif", 10, ErrUnsupportedContentType},
		{"pdf rejected", "application/pdf", 10, ErrUnsupportedContentType},
		{"too large", "image/webp", MaxImageSizeBytes + 1, ErrTooLarge},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := ValidateImageUpload(tc.contentType, tc.size)
			if tc.wantErr == nil {
				if err != nil {
					t.Fatalf("expected nil, got %v", err)
				}
				return
			}
			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("expected %v, got %v", tc.wantErr, err)
			}
		})
	}
}

func TestNormalizeContentType(t *testing.T) {
	if got := NormalizeContentType("  Image/JPEG ; q=1 "); got != "image/jpeg" {
		t.Fatalf("got %q", got)
	}
}

func TestSniffImageContentType(t *testing.T) {
	cases := []struct {
		name string
		data []byte
		want string
		ok   bool
	}{
		{"jpeg", []byte{0xFF, 0xD8, 0xFF, 0xE0}, ContentTypeJPEG, true},
		{"png", []byte{0x89, 'P', 'N', 'G', 0x0D, 0x0A, 0x1A, 0x0A}, ContentTypePNG, true},
		{"webp", append([]byte("RIFF\x00\x00\x00\x00"), []byte("WEBP")...), ContentTypeWebP, true},
		{"riff-not-webp", append([]byte("RIFF\x00\x00\x00\x00"), []byte("AVI ")...), "", false},
		{"gif rejected", []byte("GIF89a"), "", false},
		{"text", []byte("<html>not an image"), "", false},
		{"too short", []byte{0xFF}, "", false},
		{"empty", nil, "", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, ok := SniffImageContentType(tc.data)
			if got != tc.want || ok != tc.ok {
				t.Fatalf("SniffImageContentType = (%q, %v), want (%q, %v)", got, ok, tc.want, tc.ok)
			}
		})
	}
}

func TestValidateImageBytes(t *testing.T) {
	if err := ValidateImageBytes([]byte{0x89, 'P', 'N', 'G', 0x0D, 0x0A, 0x1A, 0x0A}); err != nil {
		t.Fatalf("valid png: %v", err)
	}
	if err := ValidateImageBytes(nil); !errors.Is(err, ErrEmptyContent) {
		t.Fatalf("empty: want ErrEmptyContent, got %v", err)
	}
	if err := ValidateImageBytes([]byte("application/pdf bytes")); !errors.Is(err, ErrUndecodableImage) {
		t.Fatalf("non-image: want ErrUndecodableImage, got %v", err)
	}
}

func TestReadValidatedImage(t *testing.T) {
	png := []byte{0x89, 'P', 'N', 'G', 0x0D, 0x0A, 0x1A, 0x0A, 0x00}
	got, err := ReadValidatedImage(bytes.NewReader(png))
	if err != nil {
		t.Fatalf("valid png: %v", err)
	}
	if !bytes.Equal(got, png) {
		t.Fatalf("buffered bytes differ from input")
	}

	if _, err := ReadValidatedImage(bytes.NewReader([]byte("nope"))); !errors.Is(err, ErrUndecodableImage) {
		t.Fatalf("non-image: want ErrUndecodableImage, got %v", err)
	}

	if _, err := ReadValidatedImage(nil); !errors.Is(err, ErrEmptyContent) {
		t.Fatalf("nil reader: want ErrEmptyContent, got %v", err)
	}

	// A payload over the ceiling is rejected even if it would sniff as an image.
	oversized := append([]byte{0xFF, 0xD8, 0xFF, 0xE0}, make([]byte, MaxImageSizeBytes+1)...)
	if _, err := ReadValidatedImage(bytes.NewReader(oversized)); !errors.Is(err, ErrTooLarge) {
		t.Fatalf("oversized: want ErrTooLarge, got %v", err)
	}
}
