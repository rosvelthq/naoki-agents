package image

import "testing"

func TestConstraintsFor_UnknownKind(t *testing.T) {
	if _, ok := ConstraintsFor(OwnerKind("NOPE")); ok {
		t.Fatal("expected unknown kind to be rejected")
	}
	for _, k := range []OwnerKind{OwnerUserAvatar, OwnerOrgLogo, OwnerProjectAttachment, OwnerTicketAttachment} {
		if _, ok := ConstraintsFor(k); !ok {
			t.Errorf("expected %s to be known", k)
		}
	}
}

func TestAllowsContentType(t *testing.T) {
	c, _ := ConstraintsFor(OwnerUserAvatar)
	cases := []struct {
		ct   string
		want bool
	}{
		{"image/png", true},
		{"IMAGE/PNG", true},
		{"image/jpeg; charset=binary", true},
		{"  image/webp  ", true},
		{"image/gif", false},     // not allowed for avatars
		{"image/svg+xml", false}, // XSS vector, never allowed
		{"application/pdf", false},
	}
	for _, tc := range cases {
		if got := c.AllowsContentType(tc.ct); got != tc.want {
			t.Errorf("AllowsContentType(%q) = %v, want %v", tc.ct, got, tc.want)
		}
	}
}

func TestSVGNeverAllowed(t *testing.T) {
	for k := range kindConstraints {
		c, _ := ConstraintsFor(k)
		if c.AllowsContentType(ContentTypeSVG) {
			t.Errorf("%s must not allow SVG", k)
		}
	}
}
