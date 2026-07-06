package storageobject

import (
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
