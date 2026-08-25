package awslambda

import "testing"

func TestSanitizeEnvironmentName_accentedAndLongRepo(t *testing.T) {
	projectID := "019ff979-ab6b-7a5d-b98d-0af7a1329757"
	got := sanitizeEnvironmentName(projectID, "Motor-de-Física-2D")
	if got == "" {
		t.Fatal("expected non-empty name")
	}
	instanceID := projectID + provisionerNameSeparator + got
	if len(instanceID) > cloudMapInstanceIDMaxLen {
		t.Fatalf("instance id len = %d, want <= %d (%q)", len(instanceID), cloudMapInstanceIDMaxLen, instanceID)
	}
	for _, r := range instanceID {
		if (r < 'a' || r > 'z') && (r < '0' || r > '9') && r != '-' && r != '_' {
			t.Fatalf("invalid rune %q in instance id %q", string(r), instanceID)
		}
	}
}

func TestSanitizeEnvironmentName_portafolioDevJunior(t *testing.T) {
	projectID := "019ff280-0cfa-7979-ae17-a3ad52372120"
	got := sanitizeEnvironmentName(projectID, "Portafolio-Dev-Junior")
	instanceID := projectID + provisionerNameSeparator + got
	if len(instanceID) > cloudMapInstanceIDMaxLen {
		t.Fatalf("instance id len = %d (%q)", len(instanceID), instanceID)
	}
}

func TestSanitizeEnvironmentName_stableHashForLongNames(t *testing.T) {
	projectID := "019ff979-ab6b-7a5d-b98d-0af7a1329757"
	long := "this-is-a-very-long-repository-name-that-would-break-cloud-map"
	a := sanitizeEnvironmentName(projectID, long)
	b := sanitizeEnvironmentName(projectID, long)
	if a != b {
		t.Fatalf("hash truncation not stable: %q vs %q", a, b)
	}
	if len(projectID+provisionerNameSeparator+a) > cloudMapInstanceIDMaxLen {
		t.Fatalf("still too long: %q", a)
	}
}

func TestNormalizeProvisionerName(t *testing.T) {
	tests := map[string]string{
		"Motor-de-Física-2D": "motor-de-f-sica-2d",
		"acme/cool-repo":     "acme-cool-repo",
		"Hand_Flow":          "hand-flow",
		"  WEB  ":            "web",
	}
	for input, want := range tests {
		if got := normalizeProvisionerName(input); got != want {
			t.Errorf("normalizeProvisionerName(%q) = %q, want %q", input, got, want)
		}
	}
}
