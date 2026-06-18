package docker

import (
	"testing"
	"time"

	"github.com/docker/docker/api/types/network"
)

func TestJobNetworkLabels(t *testing.T) {
	now := time.Date(2026, 6, 16, 10, 0, 0, 0, time.UTC)
	labels := jobNetworkLabels("job-abc", now)
	if labels[labelJobID] != "job-abc" {
		t.Fatalf("job id label = %q", labels[labelJobID])
	}
	parsed, err := time.Parse(time.RFC3339Nano, labels[labelCreatedAt])
	if err != nil {
		t.Fatalf("parse created_at: %v", err)
	}
	if !parsed.Equal(now) {
		t.Fatalf("created_at = %v, want %v", parsed, now)
	}
}

func TestIsProtectedOrphanJobNetwork(t *testing.T) {
	now := time.Date(2026, 6, 16, 12, 0, 0, 0, time.UTC)

	tests := []struct {
		name string
		net  network.Summary
		want bool
	}{
		{
			name: "no labels prunable",
			net:  network.Summary{Name: "njob-old"},
		},
		{
			name: "attached container protected",
			net: network.Summary{
				Name:       "njob-busy",
				Containers: map[string]network.EndpointResource{"c1": {}},
			},
			want: true,
		},
		{
			name: "recent labeled network protected",
			net: network.Summary{
				Name: "njob-recent",
				Labels: jobNetworkLabels("job-recent", now.Add(-2*time.Minute)),
			},
			want: true,
		},
		{
			name: "stale labeled network prunable",
			net: network.Summary{
				Name: "njob-stale",
				Labels: jobNetworkLabels("job-stale", now.Add(-10*time.Minute)),
			},
		},
		{
			name: "job id without timestamp protected",
			net: network.Summary{
				Name:   "njob-missing-ts",
				Labels: map[string]string{labelJobID: "job-1"},
			},
			want: true,
		},
		{
			name: "invalid timestamp protected",
			net: network.Summary{
				Name: "njob-bad-ts",
				Labels: map[string]string{
					labelJobID:     "job-1",
					labelCreatedAt: "not-a-time",
				},
			},
			want: true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := isProtectedOrphanJobNetwork(tc.net, now)
			if got != tc.want {
				t.Fatalf("isProtectedOrphanJobNetwork() = %v, want %v", got, tc.want)
			}
		})
	}
}
