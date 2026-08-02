package library

import "testing"

func TestRedactSecrets(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name    string
		log     string
		secrets map[string]string
		want    string
	}{
		{
			name:    "every occurrence goes",
			log:     "token=abc123 retry with abc123",
			secrets: map[string]string{"TOKEN": "abc123"},
			want:    "token=" + RedactionMask + " retry with " + RedactionMask,
		},
		{
			// Masking the short one first would break the long one apart and
			// leave the rest of it in the log.
			name:    "a secret contained in another is masked whole",
			log:     "key=abc123456",
			secrets: map[string]string{"SHORT": "abc", "LONG": "abc123456"},
			want:    "key=" + RedactionMask,
		},
		{
			name:    "empty values are ignored",
			log:     "nothing to hide",
			secrets: map[string]string{"UNSET": ""},
			want:    "nothing to hide",
		},
		{
			name:    "no secrets leaves the log untouched",
			log:     "plain output",
			secrets: nil,
			want:    "plain output",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if got := RedactSecrets(tc.log, tc.secrets); got != tc.want {
				t.Errorf("got %q, want %q", got, tc.want)
			}
		})
	}
}
