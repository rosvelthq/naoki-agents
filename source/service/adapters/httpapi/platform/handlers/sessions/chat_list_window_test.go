package sessions

import "testing"

func TestNormalizeSessionChatLimit(t *testing.T) {
	t.Parallel()
	if got := normalizeSessionChatLimit(0); got != sessionChatDefaultLimit {
		t.Fatalf("default: got %d", got)
	}
	if got := normalizeSessionChatLimit(-1); got != sessionChatDefaultLimit {
		t.Fatalf("negative: got %d", got)
	}
	if got := normalizeSessionChatLimit(200); got != 200 {
		t.Fatalf("passthrough: got %d", got)
	}
	if got := normalizeSessionChatLimit(5000); got != sessionChatMaxLimit {
		t.Fatalf("cap: got %d", got)
	}
}

func TestChatListFetchOffset(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name          string
		offset, limit int
		total         int
		want          int
	}{
		{name: "under limit keeps start", offset: 0, limit: 500, total: 40, want: 0},
		{name: "exact limit keeps start", offset: 0, limit: 500, total: 500, want: 0},
		{name: "over limit jumps to newest window", offset: 0, limit: 500, total: 800, want: 300},
		{name: "explicit offset unchanged", offset: 100, limit: 500, total: 800, want: 100},
		{name: "negative offset treated as zero then newest", offset: -5, limit: 200, total: 250, want: 50},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if got := chatListFetchOffset(tc.offset, tc.limit, tc.total); got != tc.want {
				t.Fatalf("got %d want %d", got, tc.want)
			}
		})
	}
}

func TestChatListNeedsRefetch_ReconcileAfterDrift(t *testing.T) {
	t.Parallel()
	// First page at offset=0 discovered total=800 → need window at 300.
	want, refetch := chatListNeedsRefetch(0, 500, 800, 0)
	if !refetch || want != 300 {
		t.Fatalf("discover: want=300 refetch=true, got want=%d refetch=%v", want, refetch)
	}
	// After window fetch, total grew (SSE persist) → reconcile once more.
	want, refetch = chatListNeedsRefetch(0, 500, 810, 300)
	if !refetch || want != 310 {
		t.Fatalf("drift: want=310 refetch=true, got want=%d refetch=%v", want, refetch)
	}
	// Stable window — stop.
	want, refetch = chatListNeedsRefetch(0, 500, 810, 310)
	if refetch || want != 310 {
		t.Fatalf("stable: want=310 refetch=false, got want=%d refetch=%v", want, refetch)
	}
	// Explicit offset keeps ASC head — never remap.
	want, refetch = chatListNeedsRefetch(100, 500, 800, 100)
	if refetch || want != 100 {
		t.Fatalf("explicit: want=100 refetch=false, got want=%d refetch=%v", want, refetch)
	}
}
