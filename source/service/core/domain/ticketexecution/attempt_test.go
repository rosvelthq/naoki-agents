package ticketexecution

import "testing"

func TestHasDelta(t *testing.T) {
	cases := []struct {
		name string
		o    WorkspaceOutcome
		want bool
	}{
		{"both empty", WorkspaceOutcome{}, false},
		{"same SHA", WorkspaceOutcome{BaseSHA: "abc", HeadSHA: "abc"}, false},
		{"head empty", WorkspaceOutcome{BaseSHA: "abc", HeadSHA: ""}, false},
		{"different SHAs", WorkspaceOutcome{BaseSHA: "abc", HeadSHA: "def"}, true},
		{"no base only head", WorkspaceOutcome{BaseSHA: "", HeadSHA: "def"}, true},
	}
	for _, c := range cases {
		if got := c.o.HasDelta(); got != c.want {
			t.Errorf("%s: HasDelta() = %v, want %v", c.name, got, c.want)
		}
	}
}
