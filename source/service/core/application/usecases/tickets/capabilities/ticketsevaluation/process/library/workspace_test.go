package library

import "testing"

func TestRepoKeyFromRemote(t *testing.T) {
	t.Parallel()
	cases := []struct {
		in, want string
	}{
		{"https://github.com/acme-org/acme-supabase.git", "acme-org/acme-supabase"},
		{"https://github.com/acme-org/acme-app", "acme-org/acme-app"},
		{"git@github.com:acme-org/acme-supabase.git", "acme-org/acme-supabase"},
		{"ssh://git@github.com/acme-org/acme-app.git", "acme-org/acme-app"},
		{"  https://github.com/acme/api.git\n", "acme/api"},
	}
	for _, tc := range cases {
		if got := RepoKeyFromRemote(tc.in); got != tc.want {
			t.Errorf("RepoKeyFromRemote(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}
