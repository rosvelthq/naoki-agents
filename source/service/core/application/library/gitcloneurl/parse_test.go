package gitcloneurl

import "testing"

func TestOwnerRepoFromRemoteURL(t *testing.T) {
	cases := []struct {
		in          string
		wantOwner   string
		wantRepo    string
		wantErr     bool
	}{
		{
			in:        "https://x-access-token:ghs_abc@github.com/naoki-private-repos/nsb-environment-frontend.git",
			wantOwner: "naoki-private-repos",
			wantRepo:  "nsb-environment-frontend",
		},
		{
			in:        "https://github.com/acme/app",
			wantOwner: "acme",
			wantRepo:  "app",
		},
		{in: "", wantErr: true},
		{in: "https://github.com/onlyowner", wantErr: true},
	}
	for _, tc := range cases {
		owner, repo, err := OwnerRepoFromRemoteURL(tc.in)
		if tc.wantErr {
			if err == nil {
				t.Fatalf("%q: expected error", tc.in)
			}
			continue
		}
		if err != nil {
			t.Fatalf("%q: %v", tc.in, err)
		}
		if owner != tc.wantOwner || repo != tc.wantRepo {
			t.Fatalf("%q: got %s/%s want %s/%s", tc.in, owner, repo, tc.wantOwner, tc.wantRepo)
		}
	}
}
