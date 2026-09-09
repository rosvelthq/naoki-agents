package thread

import "testing"

func TestAllowsReplies(t *testing.T) {
	t.Parallel()
	cases := []struct {
		typ  Type
		want bool
	}{
		{TypeDiscussion, true},
		{TypeSystem, true},
		{TypeChat, false},
		{TypeAssistant, false},
	}
	for _, tc := range cases {
		if got := tc.typ.AllowsReplies(); got != tc.want {
			t.Errorf("%s.AllowsReplies() = %v, want %v", tc.typ, got, tc.want)
		}
	}
}

func TestAllowsHumanMessageCreate(t *testing.T) {
	t.Parallel()
	cases := []struct {
		typ  Type
		want bool
	}{
		{TypeDiscussion, true},
		{TypeSystem, false},
		{TypeChat, false},
		{TypeAssistant, false},
	}
	for _, tc := range cases {
		if got := tc.typ.AllowsHumanMessageCreate(); got != tc.want {
			t.Errorf("%s.AllowsHumanMessageCreate() = %v, want %v", tc.typ, got, tc.want)
		}
	}
}

func TestAllowsHumanAttachmentUpload(t *testing.T) {
	t.Parallel()
	cases := []struct {
		typ  Type
		want bool
	}{
		{TypeDiscussion, true},
		{TypeSystem, false},
		{TypeChat, true},
		{TypeAssistant, true},
	}
	for _, tc := range cases {
		if got := tc.typ.AllowsHumanAttachmentUpload(); got != tc.want {
			t.Errorf("%s.AllowsHumanAttachmentUpload() = %v, want %v", tc.typ, got, tc.want)
		}
	}
}
