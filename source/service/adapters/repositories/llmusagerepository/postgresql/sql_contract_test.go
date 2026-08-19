package postgresql

import (
	"strings"
	"testing"
)

func TestRetryUpsertCannotRewriteInitialFinancialCalculation(t *testing.T) {
	parts := strings.SplitN(insertMessageSQL, "ON CONFLICT (turn_id, iteration)", 2)
	if len(parts) != 2 {
		t.Fatal("message upsert contract missing")
	}
	upsert := strings.SplitN(parts[1], "RETURNING id", 2)[0]
	for _, immutable := range []string{"model =", "prompt_tokens =", "completion_tokens =", "total_tokens =", "cache_read_tokens =", "cache_creation_tokens =", "cost_scaled =", "currency_code =", "pricing_status ="} {
		if strings.Contains(upsert, immutable) {
			t.Fatalf("retry rewrites immutable message field %q: %s", immutable, upsert)
		}
	}
	if !strings.Contains(insertMessageSQL, "NOT EXISTS") {
		t.Fatal("initial calculation is not idempotent")
	}
}

func TestPlateProjectionIsIncrementalAndOrganizationPeriodUsesCurrencyIndex(t *testing.T) {
	if !strings.Contains(bumpPlateSQL, "ON CONFLICT (organization_id, plate_kind, plate_id, currency_code) DO UPDATE") {
		t.Fatal("plate finalization is not an incremental upsert")
	}
	if strings.Contains(bumpPlateSQL, "COUNT(DISTINCT turn_row.id)") {
		t.Fatal("plate finalization rescans plate history")
	}
	if !strings.Contains(sumOrganizationSQL, "turn_row.currency_code = $2") {
		t.Fatal("organization period query cannot use organization/currency/completed_at index")
	}
	if strings.Contains(sumOrganizationSQL, "::int") {
		t.Fatal("organization period totals must not cast SUM/COUNT to 32-bit int")
	}
	if !strings.Contains(recoverOpenTurnsSQL, "FOR UPDATE SKIP LOCKED") {
		t.Fatal("open-turn recovery must skip rows locked by a live finalize")
	}
}
