package shell

import "testing"

func TestRedactToken(t *testing.T) {
	cases := []struct {
		name string
		in   string
		want string
	}{
		{
			name: "empty",
			in:   "",
			want: "",
		},
		{
			name: "no token",
			in:   "fatal: remote origin already exists",
			want: "fatal: remote origin already exists",
		},
		{
			name: "token in clone URL",
			in:   "Cloning from https://x-access-token:ghs_abcdef1234@github.com/foo/bar.git",
			want: "Cloning from https://x-access-token:REDACTED@github.com/foo/bar.git",
		},
		{
			name: "two tokens in one line",
			in:   "x-access-token:AAA@host x-access-token:BBB@other",
			want: "x-access-token:REDACTED@host x-access-token:REDACTED@other",
		},
		{
			name: "token followed by query string",
			in:   "https://x-access-token:ghs_xxx@github.com/foo/bar.git?arg=1",
			want: "https://x-access-token:REDACTED@github.com/foo/bar.git?arg=1",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := redactToken(tc.in); got != tc.want {
				t.Errorf("redactToken(%q) = %q, want %q", tc.in, got, tc.want)
			}
		})
	}
}
