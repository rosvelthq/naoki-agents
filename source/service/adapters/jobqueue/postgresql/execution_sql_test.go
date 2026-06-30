package postgresql

import (
	"strings"
	"testing"
)

func TestExecutionPayloadTicketIDExpr_IncludesCanonicalAndLegacy(t *testing.T) {
	expr := executionPayloadTicketIDExpr("q")
	for _, want := range []string{"q.payload->>'ticket_id'", "q.payload->'tickets'->>0"} {
		if !strings.Contains(expr, want) {
			t.Fatalf("expr %q missing %q", expr, want)
		}
	}
}

func TestExecutionTicketJoinCondition_IncludesOrganizationID(t *testing.T) {
	cond := executionTicketJoinCondition("q", "t")
	if !strings.Contains(cond, "t.organization_id = q.organization_id") {
		t.Fatalf("expected org join: %q", cond)
	}
}

func TestExecutionTicketJoinCondition_DoesNotCastPayloadToUUID(t *testing.T) {
	cond := executionTicketJoinCondition("q", "t")
	if strings.Contains(cond, "::uuid") {
		t.Fatalf("payload must not be cast to uuid: %q", cond)
	}
	if !strings.Contains(cond, "t.id::text") {
		t.Fatalf("expected text join on ticket id: %q", cond)
	}
}

func TestExecutionOrgRunningCountSubquery_ReusesPayloadExpr(t *testing.T) {
	subq := executionOrgRunningCountSubquery("p")
	payloadExpr := executionPayloadTicketIDExpr("or_")
	if !strings.Contains(subq, payloadExpr) {
		t.Fatalf("org count subquery must reuse payload expr")
	}
	if !strings.Contains(subq, "ott.organization_id = ot.organization_id") {
		t.Fatalf("org count subquery must join tracker by organization_id: %q", subq)
	}
}
