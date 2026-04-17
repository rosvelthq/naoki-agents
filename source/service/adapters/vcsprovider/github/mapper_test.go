package github

import (
	"testing"

	gh "github.com/google/go-github/v68/github"
	"naokiagents/service/core/domain/vcs"
)

// ---------------------------------------------------------------------------
// mapPRState
// ---------------------------------------------------------------------------

func TestMapPRState(t *testing.T) {
	tests := []struct {
		name string
		pr   *gh.PullRequest
		want vcs.PRState
	}{
		{
			name: "merged",
			pr:   &gh.PullRequest{Merged: gh.Ptr(true)},
			want: vcs.PRStateMerged,
		},
		{
			name: "draft",
			pr:   &gh.PullRequest{Draft: gh.Ptr(true)},
			want: vcs.PRStateDraft,
		},
		{
			name: "closed",
			pr:   &gh.PullRequest{State: gh.Ptr("closed")},
			want: vcs.PRStateClosed,
		},
		{
			name: "open",
			pr:   &gh.PullRequest{State: gh.Ptr("open")},
			want: vcs.PRStateOpen,
		},
		{
			name: "unknown state defaults to open",
			pr:   &gh.PullRequest{State: gh.Ptr("unknown")},
			want: vcs.PRStateOpen,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := mapPRState(tc.pr)
			if got != tc.want {
				t.Errorf("mapPRState = %q, want %q", got, tc.want)
			}
		})
	}
}

// ---------------------------------------------------------------------------
// mapFileStatus
// ---------------------------------------------------------------------------

func TestMapFileStatus(t *testing.T) {
	tests := []struct {
		status string
		want   vcs.FileStatus
	}{
		{"added", vcs.FileStatusAdded},
		{"removed", vcs.FileStatusRemoved},
		{"renamed", vcs.FileStatusRenamed},
		{"modified", vcs.FileStatusModified},
		{"changed", vcs.FileStatusModified},  // unknown → modified
		{"", vcs.FileStatusModified},         // empty → modified
	}

	for _, tc := range tests {
		t.Run(tc.status, func(t *testing.T) {
			got := mapFileStatus(tc.status)
			if got != tc.want {
				t.Errorf("mapFileStatus(%q) = %q, want %q", tc.status, got, tc.want)
			}
		})
	}
}

// ---------------------------------------------------------------------------
// mapReviewState
// ---------------------------------------------------------------------------

func TestMapReviewState(t *testing.T) {
	tests := []struct {
		state string
		want  vcs.ReviewState
	}{
		{"APPROVED", vcs.ReviewStateApproved},
		{"CHANGES_REQUESTED", vcs.ReviewStateChangesRequested},
		{"COMMENTED", vcs.ReviewStateCommented},
		{"DISMISSED", vcs.ReviewStateCommented}, // unknown → commented
		{"", vcs.ReviewStateCommented},           // empty → commented
	}

	for _, tc := range tests {
		t.Run(tc.state, func(t *testing.T) {
			got := mapReviewState(tc.state)
			if got != tc.want {
				t.Errorf("mapReviewState(%q) = %q, want %q", tc.state, got, tc.want)
			}
		})
	}
}
