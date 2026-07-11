package ticket

import "testing"

func TestValidateSessionTransition(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name    string
		from    Status
		to      Status
		wantErr bool
	}{
		{"noop", StatusInProgress, StatusInProgress, false},
		{"progress to review", StatusInProgress, StatusInReview, false},
		{"progress to done", StatusInProgress, StatusDone, false},
		{"progress to cancelled", StatusInProgress, StatusCancelled, false},
		{"review to progress", StatusInReview, StatusInProgress, false},
		{"review to done", StatusInReview, StatusDone, false},
		{"reject delivered", StatusDone, StatusDelivered, true},
		{"reject progress to todo", StatusInProgress, StatusToDo, true},
		{"reject progress to delivered", StatusInProgress, StatusDelivered, true},
		{"done is terminal", StatusDone, StatusInProgress, true},
		{"cancelled is terminal", StatusCancelled, StatusInProgress, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			err := ValidateSessionTransition(tc.from, tc.to)
			if tc.wantErr && err == nil {
				t.Fatalf("expected error for %s → %s", tc.from, tc.to)
			}
			if !tc.wantErr && err != nil {
				t.Fatalf("unexpected error for %s → %s: %v", tc.from, tc.to, err)
			}
		})
	}
}
