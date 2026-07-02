package image

import "testing"

func TestValidateUpload_HappyPath(t *testing.T) {
	if err := ValidateUpload(OwnerUserAvatar, "acct-1", "image/png", 1024); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestValidateUpload_Rejections(t *testing.T) {
	avatar, _ := ConstraintsFor(OwnerUserAvatar)
	cases := []struct {
		name        string
		kind        OwnerKind
		ownerID     string
		contentType string
		size        int64
	}{
		{"unknown kind", OwnerKind("NOPE"), "o", "image/png", 10},
		{"empty owner", OwnerUserAvatar, "", "image/png", 10},
		{"bad content type", OwnerUserAvatar, "o", "image/gif", 10},
		{"zero size", OwnerUserAvatar, "o", "image/png", 0},
		{"negative size", OwnerUserAvatar, "o", "image/png", -1},
		{"too large", OwnerUserAvatar, "o", "image/png", avatar.MaxSizeBytes + 1},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if err := ValidateUpload(tc.kind, tc.ownerID, tc.contentType, tc.size); err == nil {
				t.Fatal("expected error")
			}
		})
	}
}
