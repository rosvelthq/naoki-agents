package llmusage

import (
	"math"
	"strings"
	"time"
)

// Plate kinds group related turns for cumulative cost.
const (
	PlateUnknown = "unknown"
	// PlateThread is assistant chat + session chat rollup.
	PlateThread = "thread"
	PlateTicket = "ticket"
	PlateJob    = "job"
)

// Turn kinds identify what triggered one agentloop.Run (product turn).
const (
	TurnKindChat                = "chat"
	TurnKindSession             = "session"
	TurnKindAgentic             = "agentic"
	TurnKindPersistAgent        = "persist_agent"
	TurnKindTicketExecution     = "ticket_execution"
	TurnKindTicketEvaluation    = "ticket_evaluation"
	TurnKindCodeReview          = "code_review"
	TurnKindNaokifile           = "naokifile"
	TurnKindTicketDecomposition = "ticket_decomposition"
	TurnKindBacklogGeneration   = "backlog_generation"
	TurnKindNaokifileProposal   = "naokifile_proposal"
	TurnKindUnattributed        = "unattributed"
)

// MessageErrorFailed is the only value persisted in orc_llm_usage_messages.error.
// Raw provider/tool error text must never be stored (PII / secret leakage).
const MessageErrorFailed = "failed"

// CurrencyUSD is the ISO 4217 default for provider quotes today.
// Metering never assumes an unnamed currency: every row carries currency_code.
const CurrencyUSD = "USD"

const (
	CredentialSourcePlatform = "platform"
	CredentialSourceOrg      = "org"
)

const (
	PricingStatusPriced     = "priced"
	PricingStatusUnpriced   = "unpriced"
	PricingErrorCatalogMiss = "catalog_miss"
	PricingErrorAmbiguous   = "catalog_ambiguous"
)

// DefaultScaleFactor is fixed-point scale: 1 major unit = DefaultScaleFactor scaled units.
// "Scaled" means millionths of the major unit of currency_code (not ISO cash minor units).
const DefaultScaleFactor int64 = 1_000_000

// DefaultCreditsScaleFactor is the fixed-point scale for product credits.
const DefaultCreditsScaleFactor = DefaultScaleFactor

// Attribution scopes one agent-loop turn for metering.
type Attribution struct {
	OrganizationID   string
	ProjectID        string
	AccountID        string
	TurnKind         string
	PlateKind        string
	PlateID          string
	JobID            string
	Model            string
	CredentialSource string
	// CurrencyCode is ISO 4217 (e.g. "USD"). Empty → CurrencyUSD after normalize.
	CurrencyCode string
}

// Turn is one agentloop.Run rollup (product turn).
type Turn struct {
	ID                  string
	OrganizationID      string
	ProjectID           string
	AccountID           string
	TurnKind            string
	PlateKind           string
	PlateID             string
	JobID               string
	Model               string
	CredentialSource    string
	StopReason          string
	IterationCount      int
	PromptTokens        int
	CompletionTokens    int
	TotalTokens         int
	CacheReadTokens     int
	CacheCreationTokens int
	// CostScaled is fixed-point spend in currency_code major units (see CostScaleFactor).
	CostScaled         int64
	CostScaleFactor    int64
	CreditsScaled      int64
	CreditsScaleFactor int64
	CurrencyCode       string
	StartedAt          time.Time
	CompletedAt        *time.Time
	CreatedAt          time.Time
	UpdatedAt          time.Time
}

// Message is one LLM SendMessage attempt inside a turn.
type Message struct {
	ID                  string
	TurnID              string
	OrganizationID      string
	Iteration           int
	Model               string
	CredentialSource    string
	PromptTokens        int
	CompletionTokens    int
	TotalTokens         int
	CacheReadTokens     int
	CacheCreationTokens int
	CostScaled          int64
	CostScaleFactor     int64
	CreditsScaled       int64
	CreditsScaleFactor  int64
	CurrencyCode        string
	ModelPricingID      string
	ConversionID        string
	USDCreditID         string
	PricedAt            *time.Time
	PricingStatus       string
	PricingError        string
	FinishReason        string
	// Error is a stable marker only (MessageErrorFailed); never raw error text.
	Error     string
	CreatedAt time.Time
}

const (
	CalculationReasonInitial    = "initial"
	CalculationReasonCorrection = "correction"
	CalculationReasonManual     = "manual"
)

func IsCalculationReason(reason string) bool {
	switch reason {
	case CalculationReasonInitial, CalculationReasonCorrection, CalculationReasonManual:
		return true
	default:
		return false
	}
}

// PlateTotals is the lifetime cumulative cost for a tenant+currency-scoped plate.
// Product UI (SSE done) reads this. Invoices must not: use PeriodTotals.
type PlateTotals struct {
	OrganizationID     string
	PlateKind          string
	PlateID            string
	CurrencyCode       string
	TurnCount          int
	PromptTokens       int
	CompletionTokens   int
	TotalTokens        int
	CostScaled         int64
	CostScaleFactor    int64
	CreditsScaled      int64
	CreditsScaleFactor int64
	UnpricedMessages   int
}

// PeriodTotals is completed-turn spend for one tenant+currency in a half-open
// window [From, To). Billing/invoicing reads this, not plate lifetime rollups.
type PeriodTotals struct {
	OrganizationID     string
	CurrencyCode       string
	TurnCount          int64
	PromptTokens       int64
	CompletionTokens   int64
	TotalTokens        int64
	CostScaled         int64
	CostScaleFactor    int64
	CreditsScaled      int64
	CreditsScaleFactor int64
	UnpricedMessages   int64
}

// NormalizeAttribution fills defaults so every turn is measurable.
func NormalizeAttribution(a Attribution) Attribution {
	if a.TurnKind == "" {
		a.TurnKind = TurnKindUnattributed
	}
	if a.PlateKind == "" {
		a.PlateKind = PlateUnknown
	}
	a.CurrencyCode = NormalizeCurrencyCode(a.CurrencyCode)
	if a.CredentialSource != CredentialSourceOrg {
		a.CredentialSource = CredentialSourcePlatform
	}
	return a
}

// NormalizeCurrencyCode returns a canonical ISO 4217 code (default CurrencyUSD).
func NormalizeCurrencyCode(code string) string {
	code = strings.ToUpper(strings.TrimSpace(code))
	if code == "" {
		return CurrencyUSD
	}
	return code
}

// SanitizeMessageError maps any non-empty error to MessageErrorFailed.
func SanitizeMessageError(errText string) string {
	if errText == "" {
		return ""
	}
	return MessageErrorFailed
}

// MajorToScaled converts a provider major-unit float into fixed-point scaled units.
// Negative and non-finite inputs clamp to 0.
func MajorToScaled(major float64) int64 {
	if major <= 0 || math.IsNaN(major) || math.IsInf(major, 0) {
		return 0
	}
	return int64(math.Round(major * float64(DefaultScaleFactor)))
}

// ScaledToMajor converts fixed-point cost_scaled units to a display float in major units.
// Prefer CostScaled for billing math; use this only at API/SSE edges.
// scaled is interpreted at DefaultScaleFactor (canonical aggregate / turn totals).
func ScaledToMajor(scaled int64) float64 {
	return ScaledToMajorWithFactor(scaled, DefaultScaleFactor)
}

// ScaledToMajorWithFactor converts fixed-point units using an explicit divisor.
func ScaledToMajorWithFactor(scaled, scaleFactor int64) float64 {
	if scaled <= 0 {
		return 0
	}
	scaleFactor = NormalizeFactor(scaleFactor)
	return float64(scaled) / float64(scaleFactor)
}

// CreditsToMajor converts fixed-point credits_scaled units to a display float.
func CreditsToMajor(creditsScaled int64, creditsScaleFactor int64) float64 {
	if creditsScaled <= 0 {
		return 0
	}
	creditsScaleFactor = NormalizeCreditsFactor(creditsScaleFactor)
	return float64(creditsScaled) / float64(creditsScaleFactor)
}
