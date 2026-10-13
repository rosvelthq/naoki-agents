package awskms

import "testing"

func TestTaskRole_OnlyOnECS(t *testing.T) {
	t.Setenv("AWS_CONTAINER_CREDENTIALS_RELATIVE_URI", "")
	if got := taskRole(); got != nil {
		t.Fatalf("outside ECS the default chain must stay: %d options", len(got))
	}
	t.Setenv("AWS_CONTAINER_CREDENTIALS_RELATIVE_URI", "/v2/credentials/abc")
	if got := taskRole(); len(got) != 1 {
		t.Fatalf("on ECS the task role must be pinned: %d options", len(got))
	}
}
