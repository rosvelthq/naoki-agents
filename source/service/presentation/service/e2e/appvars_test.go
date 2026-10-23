//go:build integration

package e2e_test

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	llmusagerepo "naokiagents/service/adapters/repositories/llmusagerepository/postgresql"
	recalculate "naokiagents/service/core/application/usecases/orchestrator/capabilities/llmusage/recalculate"
	"naokiagents/service/core/domain/appvars"
	"naokiagents/service/core/domain/llmusage"
	"naokiagents/service/core/ports/output"
	"naokiagents/service/infrastructure/postgresql"
	"naokiagents/service/presentation/service/e2e/internal/integration"
	"naokiagents/service/presentation/service/internal/bootstrap/env"
)

func TestAppvars_RealLoadersAndDomainSnapshotStayInParity(t *testing.T) {
	deps := integration.Dependencies(t)
	rows, err := deps.DB.QueryContext(context.Background(), `
		SELECT function_name FROM apv_loaders ORDER BY function_name`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var names []string
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			t.Fatal(err)
		}
		names = append(names, name)
	}
	want := []string{"apv_fnload_entries", "apv_fnload_llms", "apv_fnload_usdconv", "apv_fnload_usdcred"}
	if len(names) != len(want) {
		t.Fatalf("loaders=%v", names)
	}
	for i := range want {
		if names[i] != want[i] {
			t.Fatalf("loaders=%v", names)
		}
	}

	assertSnapshotValue(t, "EXTERNALS:LLMS:DEEPSEEK:MODELS:DEEPSEEK_V4_FLASH_0731:NAME", "deepseek-v4-flash")
	assertSnapshotValue(t, "EXTERNALS:LLMS:DEEPSEEK:MODELS:DEEPSEEK_V4_FLASH_0731:RELEASE", "0731")
	assertSnapshotValue(t, "EXTERNALS:LLMS:DEEPSEEK:MODELS:DEEPSEEK_V4_FLASH_0731:MAX_TOKEN_CAPACITY", "1000000")
	assertSnapshotValue(t, "EXTERNALS:LLMS:DEEPSEEK:MODELS:DEEPSEEK_V4_FLASH_0731:TOKEN_LIMIT_PERCENTAGE", "85")
	assertSnapshotValue(t, "EXTERNALS:LLMS:DEEPSEEK:MODELS:DEEPSEEK_V4_FLASH_0731:PRICING:ENUM", "OFF_PEAK,PEAK_010000_040000,PEAK_060000_100000")
	assertSnapshotValue(t, "EXTERNALS:LLMS:DEEPSEEK:MODELS:DEEPSEEK_V4_FLASH_0731:PRICING:PEAK_010000_040000:CPM_ICH_SCALED", "6000")
	assertSnapshotValue(t, "EXTERNALS:LLMS:DEEPSEEK:MODELS:DEEPSEEK_V4_FLASH_0731:PRICING:PEAK_010000_040000:UTC_ACTIVE_START", "01:00:00")
	assertSnapshotValue(t, "EXTERNALS:LLMS:DEEPSEEK:MODELS:DEEPSEEK_V4_FLASH_0731:PRICING:PEAK_060000_100000:UTC_ACTIVE_START", "06:00:00")
	assertSnapshotValue(t, "EXTERNALS:LLMS:GEMINI:MODELS:GEMINI_3_8_FLASH_3_8:NAME", "gemini-3.8-flash")
	assertSnapshotValue(t, "EXTERNALS:LLMS:GEMINI:MODELS:GEMINI_3_8_FLASH_3_8:RELEASE", "3.8")
	assertSnapshotValue(t, "EXTERNALS:LLMS:GEMINI:MODELS:GEMINI_3_8_FLASH_3_8:MAX_TOKEN_CAPACITY", "1048576")
	assertSnapshotValue(t, "EXTERNALS:LLMS:GEMINI:ADAPTER", "gemini_native")
	assertSnapshotValue(t, "EXTERNALS:LLMS:GEMINI:DEFAULT_MODEL", "gemini-2.5-flash")
	assertLLMSEnumContains(t, "ANTHROPIC", "DEEPSEEK", "GEMINI", "OPENAI")
	assertSnapshotValue(t, "INTERNALS:USD_CONVERSIONS:ENUM", "USD")
	assertSnapshotValue(t, "INTERNALS:USD_CONVERSIONS:USD:SCALE_FACTOR", "1000000")
	var creditEnum, baseCreditID string
	if err := deps.DB.QueryRow(`
		SELECT string_agg(id::text, ',' ORDER BY id)
		FROM apv_usd_credits`).Scan(&creditEnum); err != nil {
		t.Fatal(err)
	}
	if err := deps.DB.QueryRow(`
		SELECT id::text
		FROM apv_usd_credits
		WHERE exclusive_to_model_id IS NULL`).Scan(&baseCreditID); err != nil {
		t.Fatal(err)
	}
	assertSnapshotValue(t, "INTERNALS:LLM_CREDITS:ENUM", creditEnum)
	assertSnapshotValue(t, "INTERNALS:LLM_CREDITS:"+baseCreditID+":USD_PER_CREDIT_SCALED", "100000")
	if _, ok := env.OverlaySnapshot()[env.ResolveKey("INTERNALS:LLM_CREDITS:"+baseCreditID+":EFFECTIVE_TO")]; ok {
		t.Fatal("SQL NULL must remain absent from the dotenv snapshot")
	}
	if _, ok := env.OverlaySnapshot()[env.ResolveKey("INTERNALS:LLM_CREDITS:"+baseCreditID+":EXCLUSIVE_TO_MODEL_ID")]; ok {
		t.Fatal("base credit must not publish EXCLUSIVE_TO_MODEL_ID")
	}
	if _, ok := env.OverlaySnapshot()[env.ResolveKey("EXTERNALS:LLMS:DEEPSEEK:MODELS:DEEPSEEK_V4_FLASH_0731:PRICING:OFF_PEAK:CMP_ICH_SCALED")]; ok {
		t.Fatal("legacy CMP typo must not be published")
	}

	quote, err := deps.Infra.LLMPricing.QuoteLLMUsage(appvars.PriceInput{
		Model: "deepseek/deepseek-v4-flash", At: time.Now().UTC(), PromptTokens: 1_000_000,
	})
	if err != nil || quote.ModelPricingID == "" || quote.ConversionID == "" || quote.USDCreditID == "" {
		t.Fatalf("catalog quote=%+v err=%v", quote, err)
	}

	at := time.Now().UTC()
	caps38 := deps.Infra.LLMPricing.ModelCapabilities("gemini-3.8-flash", at)
	if err := appvars.ValidateCapabilities(caps38); err != nil {
		t.Fatalf("gemini-3.8-flash capabilities invalid: %v (%#v)", err, caps38)
	}
	if caps38.ReasoningDefault() != "MEDIUM" {
		t.Fatalf("gemini-3.8-flash reasoning default=%q want MEDIUM", caps38.ReasoningDefault())
	}
	if caps38.Sampling != nil {
		t.Fatalf("gemini-3.8-flash must omit sampling, got %#v", caps38.Sampling)
	}
	caps25 := deps.Infra.LLMPricing.ModelCapabilities("gemini-2.5-flash", at)
	if err := appvars.ValidateCapabilities(caps25); err != nil {
		t.Fatalf("gemini-2.5-flash capabilities invalid: %v", err)
	}
	if caps25.Reasoning != nil {
		t.Fatalf("gemini-2.5-flash must omit reasoning, got %#v", caps25.Reasoning)
	}
	if caps25.Sampling == nil || caps25.Sampling.Temperature == nil {
		t.Fatalf("gemini-2.5-flash must seed temperature sampling, got %#v", caps25)
	}
	var ok bool
	if err := deps.DB.QueryRow(`
		SELECT capabilities @> '{"reasoning":{"default":"MEDIUM"}}'::jsonb
		FROM apv_llm_models WHERE model = 'gemini-3.8-flash'`).Scan(&ok); err != nil {
		t.Fatal(err)
	}
	if !ok {
		t.Fatal("db capabilities for gemini-3.8-flash missing reasoning.default=MEDIUM")
	}
}

func assertSnapshotValue(t *testing.T, key, want string) {
	t.Helper()
	entry, ok := env.OverlaySnapshot()[env.ResolveKey(key)]
	if !ok || entry.Value != want {
		t.Fatalf("%s=%q ok=%v want %q", key, entry.Value, ok, want)
	}
}

func assertLLMSEnumContains(t *testing.T, want ...string) {
	t.Helper()
	entry, ok := env.OverlaySnapshot()[env.ResolveKey("EXTERNALS:LLMS_ENUM")]
	if !ok {
		t.Fatal("EXTERNALS:LLMS_ENUM missing from loader snapshot")
	}
	parts := map[string]struct{}{}
	for _, p := range strings.Split(entry.Value, ",") {
		p = strings.TrimSpace(p)
		if p != "" {
			parts[p] = struct{}{}
		}
	}
	for _, w := range want {
		if _, ok := parts[w]; !ok {
			t.Fatalf("EXTERNALS:LLMS_ENUM=%q missing %q", entry.Value, w)
		}
	}
}

func TestLLMUsage_CorrectionBecomesTheOnlyEffectiveCost(t *testing.T) {
	deps := integration.Dependencies(t)
	var accountID, organizationID string
	if err := deps.DB.QueryRow(`
		INSERT INTO idn_accounts (rid, name)
		VALUES (uuidv7(), 'appvars metering e2e') RETURNING id`).Scan(&accountID); err != nil {
		t.Fatal(err)
	}
	if err := deps.DB.QueryRow(`
		INSERT INTO org_organizations (name, namespace, creator_account_id)
		VALUES ('appvars metering e2e', 'appvars-metering-' || $1, $1::uuid)
		RETURNING id`, accountID).Scan(&organizationID); err != nil {
		t.Fatal(err)
	}

	repository := llmusagerepo.NewRepository(postgresql.New(deps.DB))
	turn, err := repository.StartTurn(context.Background(), llmusage.Attribution{
		OrganizationID: organizationID, AccountID: accountID,
		TurnKind: llmusage.TurnKindChat, PlateKind: llmusage.PlateThread,
		PlateID: accountID, Model: "deepseek-v4-flash", CurrencyCode: "USD",
	})
	if err != nil {
		t.Fatal(err)
	}
	_, initialPlate, err := repository.FinalizeTurn(context.Background(), output.FinalizeTurnInput{
		TurnID: turn.ID,
		Attr: llmusage.Attribution{
			OrganizationID: organizationID, AccountID: accountID,
			TurnKind: llmusage.TurnKindChat, PlateKind: llmusage.PlateThread,
			PlateID: accountID, Model: "deepseek-v4-flash", CurrencyCode: "USD",
		},
		Messages: []llmusage.Message{{
			Iteration: 1, Model: "deepseek-v4-flash",
			PromptTokens: 1_000_000, TotalTokens: 1_000_000,
			PricingStatus: llmusage.PricingStatusUnpriced,
			PricingError:  llmusage.PricingErrorCatalogMiss,
		}},
		Patch: llmusage.Turn{Model: "deepseek-v4-flash", IterationCount: 1, PromptTokens: 1_000_000, TotalTokens: 1_000_000},
	})
	if err != nil {
		t.Fatal(err)
	}
	if initialPlate.CostScaled != 0 || initialPlate.UnpricedMessages != 1 {
		t.Fatalf("initial plate=%+v", initialPlate)
	}
	var messageID string
	if err := deps.DB.QueryRow(`SELECT id FROM orc_llm_usage_messages WHERE turn_id = $1::uuid`, turn.ID).Scan(&messageID); err != nil {
		t.Fatal(err)
	}

	service := deps.UseCases.RecalculateLLMUsage
	// After DeepSeek V4.1 Flash rate cut (seed effective_from 2026-09-10 04:00 UTC).
	offPeak := time.Date(2026, 9, 15, 5, 0, 0, 0, time.UTC)
	peak := time.Date(2026, 9, 15, 7, 0, 0, 0, time.UTC)
	if _, err := service.Execute(context.Background(), recalculate.Command{MessageID: messageID, PricedAt: offPeak, Reason: llmusage.CalculationReasonManual}); err != nil {
		t.Fatal(err)
	}
	if _, err := service.Execute(context.Background(), recalculate.Command{MessageID: messageID, PricedAt: peak, Reason: llmusage.CalculationReasonCorrection}); err != nil {
		t.Fatal(err)
	}

	var initialCost, effectiveCost int64
	var calculationRows, effectiveRows int
	if err := deps.DB.QueryRow(`
		SELECT min(computed_usd_cost_scaled), max(computed_usd_cost_scaled), count(*)
		FROM orc_llm_usage_message_calculations
		WHERE message_id = $1::uuid`, messageID).Scan(&initialCost, &effectiveCost, &calculationRows); err != nil {
		t.Fatal(err)
	}
	if initialCost >= effectiveCost || calculationRows != 2 {
		t.Fatalf("initial=%d corrected=%d calculations=%d", initialCost, effectiveCost, calculationRows)
	}
	if err := deps.DB.QueryRow(`
		SELECT count(*)
		FROM orc_llm_usage_message_effective
		WHERE id = $1::uuid AND cost_scaled = $2`, messageID, effectiveCost).Scan(&effectiveRows); err != nil {
		t.Fatal(err)
	}
	if effectiveRows != 1 {
		t.Fatalf("effective cost=%d rows=%d", effectiveCost, effectiveRows)
	}
	var pricedAt time.Time
	var reason string
	if err := deps.DB.QueryRow(`
		SELECT priced_at, reason
		FROM orc_llm_usage_message_effective
		WHERE id = $1::uuid`, messageID).Scan(&pricedAt, &reason); err != nil {
		t.Fatal(err)
	}
	if !pricedAt.Equal(peak) || reason != llmusage.CalculationReasonCorrection {
		t.Fatalf("priced_at=%s reason=%q", pricedAt, reason)
	}
	plate, err := repository.SumPlate(context.Background(), organizationID, llmusage.PlateThread, accountID, "USD")
	if err != nil {
		t.Fatal(err)
	}
	if plate.CostScaled != effectiveCost || plate.UnpricedMessages != 0 || plate.TurnCount != 1 {
		t.Fatalf("corrected plate=%+v effective_cost=%d", plate, effectiveCost)
	}
	var turnCost int64
	if err := deps.DB.QueryRow(`SELECT cost_scaled FROM orc_llm_usage_turns WHERE id = $1::uuid`, turn.ID).Scan(&turnCost); err != nil {
		t.Fatal(err)
	}
	if turnCost != effectiveCost {
		t.Fatalf("turn cost=%d effective cost=%d", turnCost, effectiveCost)
	}
}

func TestLLMUsage_CorrectionBeforeFinalizeClosesWithEffectiveCost(t *testing.T) {
	deps := integration.Dependencies(t)
	var accountID, organizationID string
	if err := deps.DB.QueryRow(`
		INSERT INTO idn_accounts (rid, name)
		VALUES (uuidv7(), 'appvars pre-finalize metering e2e') RETURNING id`).Scan(&accountID); err != nil {
		t.Fatal(err)
	}
	if err := deps.DB.QueryRow(`
		INSERT INTO org_organizations (name, namespace, creator_account_id)
		VALUES ('appvars pre-finalize metering e2e', 'appvars-prefinalize-' || $1, $1::uuid)
		RETURNING id`, accountID).Scan(&organizationID); err != nil {
		t.Fatal(err)
	}

	repository := llmusagerepo.NewRepository(postgresql.New(deps.DB))
	attr := llmusage.Attribution{
		OrganizationID: organizationID, AccountID: accountID,
		TurnKind: llmusage.TurnKindChat, PlateKind: llmusage.PlateThread,
		PlateID: accountID, Model: "deepseek-v4-flash", CurrencyCode: "USD",
	}
	turn, err := repository.StartTurn(context.Background(), attr)
	if err != nil {
		t.Fatal(err)
	}
	message := llmusage.Message{
		TurnID: turn.ID, OrganizationID: organizationID,
		Iteration: 1, Model: "deepseek-v4-flash",
		PromptTokens: 1_000_000, TotalTokens: 1_000_000,
		PricingStatus: llmusage.PricingStatusUnpriced,
		PricingError:  llmusage.PricingErrorCatalogMiss,
	}
	if err := repository.RecordMessage(context.Background(), message); err != nil {
		t.Fatal(err)
	}
	var messageID string
	if err := deps.DB.QueryRow(`
		SELECT id FROM orc_llm_usage_messages
		WHERE turn_id = $1::uuid AND iteration = 1`, turn.ID).Scan(&messageID); err != nil {
		t.Fatal(err)
	}
	if _, err := deps.UseCases.RecalculateLLMUsage.Execute(context.Background(), recalculate.Command{
		MessageID: messageID,
		PricedAt:  time.Date(2026, 9, 15, 5, 0, 0, 0, time.UTC),
		Reason:    llmusage.CalculationReasonManual,
	}); err != nil {
		t.Fatal(err)
	}

	closed, plate, err := repository.FinalizeTurn(context.Background(), output.FinalizeTurnInput{
		TurnID: turn.ID, Attr: attr, Messages: []llmusage.Message{message},
		Patch: llmusage.Turn{
			Model: "deepseek-v4-flash", IterationCount: 1,
			PromptTokens: 1_000_000, TotalTokens: 1_000_000,
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if closed.CostScaled == 0 || plate.CostScaled != closed.CostScaled || plate.UnpricedMessages != 0 {
		t.Fatalf("closed=%+v plate=%+v", closed, plate)
	}
}

// Run after a local supabase db reset: exercises migration/seed coexistence and
// quotes through the real repository snapshot, including the UTC price boundary.
func TestAppvars_VertexAndGeminiCatalog(t *testing.T) {
	deps := integration.Dependencies(t)
	ctx := context.Background()
	tx, err := deps.DB.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	for _, name := range []string{
		"migrations/20261023000000_vertex_deepseek_and_gemini_flash_pricing.sql",
		"migrations/20261023000000_vertex_deepseek_and_gemini_flash_pricing.sql",
		"seed/apv_llm_models.sql", "seed/apv_llm_models_pricings.sql",
	} {
		sql, err := os.ReadFile(filepath.Join("../../../../../supabase", name))
		if err != nil {
			t.Fatal(err)
		}
		if _, err := tx.ExecContext(ctx, string(sql)); err != nil {
			t.Fatalf("reapply %s: %v", name, err)
		}
	}
	for _, tc := range []struct {
		model  string
		prices int
	}{{"deepseek-v4.1-flash-maas", 1}, {"gemini-3.8-flash", 2}} {
		var models, prices int
		if err := tx.QueryRowContext(ctx, `SELECT count(DISTINCT m.id), count(p.id)
   FROM apv_llm_models m JOIN apv_llm_model_pricings p ON p.model_id = m.id
   WHERE m.model = $1`, tc.model).Scan(&models, &prices); err != nil {
			t.Fatal(err)
		}
		if models != 1 || prices != tc.prices {
			t.Fatalf("%s: models=%d prices=%d", tc.model, models, prices)
		}
	}
	if err := tx.Rollback(); err != nil {
		t.Fatal(err)
	}

	for _, tc := range []struct {
		model, at string
		cost      int64
		limit     int
	}{
		{"deepseek-v4.1-flash-maas", "2026-10-23T12:00:00Z", 1530000, 750000},
		{"gemini-3.8-flash", "2026-12-31T23:59:59.999999999Z", 4575000, 891289},
		{"gemini-3.8-flash", "2027-01-01T00:00:00Z", 9150000, 891289},
	} {
		at, err := time.Parse(time.RFC3339Nano, tc.at)
		if err != nil {
			t.Fatal(err)
		}
		quote, err := deps.Infra.LLMPricing.QuoteLLMUsage(appvars.PriceInput{Model: tc.model, At: at, PromptTokens: 1000000, CacheReadTokens: 1000000, CompletionTokens: 1000000})
		if err != nil {
			t.Fatal(err)
		}
		if quote.CostScaled != tc.cost || quote.CostScaleFactor != 1000000 || quote.ModelPricingID == "" || quote.USDCreditID == "" {
			t.Fatalf("%s at %s: quote=%+v", tc.model, tc.at, quote)
		}
		limit, err := deps.Infra.LLMPricing.ModelLimits(tc.model, at)
		if err != nil || limit != tc.limit || !deps.Infra.LLMPricing.SupportsVision(tc.model, at) || deps.Infra.LLMPricing.ModelCapabilities(tc.model, at).ReasoningDefault() != "MEDIUM" {
			t.Fatalf("%s: limit=%d err=%v", tc.model, limit, err)
		}
	}
}
