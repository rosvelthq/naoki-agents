// Package appvars owns the runtime-variable and financial-catalog snapshot.
package appvars

import (
	"errors"
	"fmt"
	"maps"
	"sort"
	"strings"
	"sync/atomic"
	"time"

	"naokiagents/service/core/domain/llmusage"
)

var (
	// ErrModelNotPriced refuses platform calls without a usable billing quote.
	ErrModelNotPriced   = errors.New("llm: model has no active pricing")
	ErrCatalogMiss      = errors.New("appvars: catalog revision not found")
	ErrCatalogInactive  = errors.New("appvars: catalog identity has no active revision")
	ErrCatalogAmbiguous = errors.New("appvars: catalog revision is ambiguous")
)

type Entry struct {
	Value    string
	Override bool
}

type SnapshotData struct {
	Entries     map[string]Entry
	Models      []LLMModel
	Pricings    []LLMModelPricing
	Conversions []USDConversion
	Credits     []USDCredit
}

type LLMModel struct {
	ID                          string
	Provider                    string
	Key                         string
	Model                       string
	Release                     string
	MaxTokenCapacity            int
	SoftCapacityLimitPercentage int
	SupportsVision              bool
	Capabilities                ModelCapabilities
	PublishedAt                 time.Time
	RetiredAt                   *time.Time
}

type LLMModelPricing struct {
	ID, ModelID, Tier, Currency  string
	CPMICHScaled                 int64
	CPMICMScaled                 int64
	CPMOutScaled                 int64
	ScaleFactor                  int64
	UTCActiveStart, UTCActiveEnd *time.Time
	PromptTokensFrom             int
	PromptTokensTo               *int
	EffectiveFrom                time.Time
	EffectiveTo                  *time.Time
}

type USDConversion struct {
	ID, Currency         string
	ConversionRateScaled int64
	ScaleFactor          int64
	EffectiveFrom        time.Time
	EffectiveTo          *time.Time
}

type USDCredit struct {
	ID, ExclusiveToModelID string
	USDPerCreditScaled     int64
	ScaleFactor            int64
	EffectiveFrom          time.Time
	EffectiveTo            *time.Time
}

// PriceInput is the provider usage needed to price one LLM message.
type PriceInput struct {
	Model               string
	At                  time.Time
	PromptTokens        int
	CompletionTokens    int
	CacheReadTokens     int
	CacheCreationTokens int
}

// PriceQuote is the catalog provenance attached to one priced LLM message.
type PriceQuote struct {
	ModelPricingID     string
	ConversionID       string
	USDCreditID        string
	CostScaled         int64
	CostScaleFactor    int64
	CreditsScaled      int64
	CreditsScaleFactor int64
	CurrencyCode       string
	PricedAt           time.Time
}

type snapshot struct {
	entries         map[string]Entry
	modelsByName    map[string][]LLMModel
	pricingsByModel map[string][]LLMModelPricing
	fxByCurrency    map[string][]USDConversion
	credits         []USDCredit
}

type Registry struct {
	value atomic.Pointer[snapshot]
}

func NewRegistry() *Registry {
	r := &Registry{}
	r.value.Store(emptySnapshot())
	return r
}

func emptySnapshot() *snapshot {
	return &snapshot{
		entries:         map[string]Entry{},
		modelsByName:    map[string][]LLMModel{},
		pricingsByModel: map[string][]LLMModelPricing{},
		fxByCurrency:    map[string][]USDConversion{},
	}
}

func (r *Registry) Replace(data SnapshotData) error {
	next, err := compile(data)
	if err != nil {
		return err
	}
	r.value.Store(next)
	return nil
}

func compile(data SnapshotData) (*snapshot, error) {
	next := emptySnapshot()
	next.entries = make(map[string]Entry, len(data.Entries))
	entrySources := make(map[string]string, len(data.Entries))
	for sourceKey, entry := range data.Entries {
		key := CanonicalKey(sourceKey)
		entry.Value = strings.TrimSpace(entry.Value)
		if key == "" || entry.Value == "" || strings.HasPrefix(strings.ToLower(entry.Value), "secret:") {
			continue
		}
		if previous, exists := entrySources[key]; exists {
			return nil, fmt.Errorf(
				"appvars: env keys %q and %q both canonicalize to %q",
				previous,
				sourceKey,
				key,
			)
		}
		entrySources[key] = sourceKey
		next.entries[key] = entry
	}

	modelIDs := make(map[string]struct{}, len(data.Models))
	for _, model := range data.Models {
		if model.ID == "" || model.Provider == "" || model.Key == "" || model.Model == "" || model.Release == "" {
			return nil, fmt.Errorf("appvars: model has empty identity")
		}
		if model.MaxTokenCapacity <= 0 || model.SoftCapacityLimitPercentage <= 0 {
			return nil, fmt.Errorf("appvars: invalid limits for %s/%s", model.Provider, model.Model)
		}
		modelIDs[model.ID] = struct{}{}
		names := []string{
			model.Model,
			model.Provider + "/" + model.Model,
			model.Provider + "/" + model.Model + "/" + model.Release,
			model.Provider + ":" + model.Model,
			model.Key,
			model.Provider + "_" + model.Key,
		}
		seenNames := make(map[string]struct{}, len(names))
		for _, name := range names {
			key := normalizeModel(name)
			if key == "" {
				continue
			}
			if _, exists := seenNames[key]; exists {
				continue
			}
			seenNames[key] = struct{}{}
			next.modelsByName[key] = append(next.modelsByName[key], model)
		}
	}

	for _, pricing := range data.Pricings {
		if pricing.ID == "" || pricing.ModelID == "" || pricing.Tier == "" || pricing.Currency == "" || pricing.ScaleFactor <= 0 {
			return nil, fmt.Errorf("appvars: pricing has invalid identity or scale")
		}
		if _, ok := modelIDs[pricing.ModelID]; !ok {
			return nil, fmt.Errorf("appvars: pricing %s references unknown model %s", pricing.ID, pricing.ModelID)
		}
		if (pricing.UTCActiveStart == nil) != (pricing.UTCActiveEnd == nil) {
			return nil, fmt.Errorf("appvars: pricing %s has an incomplete UTC window", pricing.ID)
		}
		if pricing.PromptTokensFrom < 0 {
			return nil, fmt.Errorf("appvars: pricing %s has a negative prompt-token floor", pricing.ID)
		}
		if pricing.PromptTokensTo != nil && *pricing.PromptTokensTo <= pricing.PromptTokensFrom {
			return nil, fmt.Errorf("appvars: pricing %s has an inverted prompt-token range", pricing.ID)
		}
		next.pricingsByModel[pricing.ModelID] = append(next.pricingsByModel[pricing.ModelID], pricing)
	}

	for _, conversion := range data.Conversions {
		if conversion.ID == "" || conversion.Currency == "" || conversion.ConversionRateScaled <= 0 || conversion.ScaleFactor <= 0 {
			return nil, fmt.Errorf("appvars: invalid USD conversion for %q", conversion.Currency)
		}
		currency := strings.ToUpper(strings.TrimSpace(conversion.Currency))
		next.fxByCurrency[currency] = append(next.fxByCurrency[currency], conversion)
	}

	next.credits = append([]USDCredit(nil), data.Credits...)
	for _, credit := range next.credits {
		if credit.ID == "" || credit.USDPerCreditScaled <= 0 || credit.ScaleFactor <= 0 {
			return nil, fmt.Errorf("appvars: invalid USD credit %q", credit.ID)
		}
		if credit.ExclusiveToModelID != "" {
			if _, ok := modelIDs[credit.ExclusiveToModelID]; !ok {
				return nil, fmt.Errorf("appvars: USD credit %s references unknown model %s", credit.ID, credit.ExclusiveToModelID)
			}
		}
	}

	return next, nil
}

func (r *Registry) Lookup(key string) (Entry, bool) {
	s := r.value.Load()
	if s == nil {
		return Entry{}, false
	}
	entry, ok := s.entries[CanonicalKey(key)]
	return entry, ok
}

func (r *Registry) Entries() map[string]Entry {
	s := r.value.Load()
	if s == nil {
		return map[string]Entry{}
	}
	return maps.Clone(s.entries)
}

func (r *Registry) QuoteLLMUsage(input PriceInput) (PriceQuote, error) {
	at := input.At.UTC()
	if at.IsZero() {
		at = time.Now().UTC()
	}
	s := r.value.Load()
	if s == nil {
		return PriceQuote{}, ErrCatalogMiss
	}
	model, err := selectModel(s.modelsByName[normalizeModel(input.Model)], at)
	if err != nil {
		return PriceQuote{}, fmt.Errorf("quote model %q: %w", input.Model, err)
	}
	pricing, err := selectPricing(s.pricingsByModel[model.ID], at, inputPromptTokens(input))
	if err != nil {
		return PriceQuote{}, fmt.Errorf("quote pricing for model %q: %w", input.Model, err)
	}

	nativeCost := priceTokens(input.CacheReadTokens, pricing.CPMICHScaled, pricing.ScaleFactor)
	nativeCost += priceTokens(input.PromptTokens+input.CacheCreationTokens, pricing.CPMICMScaled, pricing.ScaleFactor)
	nativeCost += priceTokens(input.CompletionTokens, pricing.CPMOutScaled, pricing.ScaleFactor)
	conversion, err := selectConversion(s.fxByCurrency[strings.ToUpper(pricing.Currency)], at)
	if err != nil {
		return PriceQuote{}, fmt.Errorf("quote %s conversion: %w", pricing.Currency, err)
	}
	credit, err := selectCredit(s.credits, model.ID, at)
	if err != nil {
		return PriceQuote{}, fmt.Errorf("quote credit for model %q: %w", input.Model, err)
	}
	costScaled := mulDivRound(nativeCost, conversion.ConversionRateScaled, conversion.ScaleFactor)
	creditsScaled, creditsScaleFactor := creditsFromUSDCost(costScaled, credit)
	// Catalog may stamp arbitrary scale factors. Quote returns catalog-native
	// amounts so message rows keep full precision; aggregators must Canonical*.
	return PriceQuote{
		ModelPricingID: pricing.ID, ConversionID: conversion.ID, USDCreditID: credit.ID,
		CostScaled: costScaled, CostScaleFactor: conversion.ScaleFactor,
		CreditsScaled: creditsScaled, CreditsScaleFactor: creditsScaleFactor,
		CurrencyCode: "USD", PricedAt: at,
	}, nil
}

func (r *Registry) ModelLimits(model string, at time.Time) (int, error) {
	current, err := r.selectActiveModel(model, at)
	if err != nil {
		return 0, fmt.Errorf("model limits for %q: %w", model, err)
	}
	return current.MaxTokenCapacity * current.SoftCapacityLimitPercentage / 100, nil
}

// SupportsVision reports whether the active catalog revision for model accepts
// image input. Unknown or inactive models return false without error.
func (r *Registry) SupportsVision(model string, at time.Time) bool {
	current, err := r.selectActiveModel(model, at)
	if err != nil {
		return false
	}
	return current.SupportsVision
}

// ModelCapabilities returns request-shaping policy for the active catalog row.
// Unknown or inactive models return an empty policy (fail-soft).
func (r *Registry) ModelCapabilities(model string, at time.Time) ModelCapabilities {
	current, err := r.selectActiveModel(model, at)
	if err != nil {
		return ModelCapabilities{}
	}
	return current.Capabilities
}

// ActiveModels lists the catalog models live at at, ordered by provider then model.
func (r *Registry) ActiveModels(at time.Time) []LLMModel {
	s := r.value.Load()
	if s == nil {
		return nil
	}
	if at.IsZero() {
		at = time.Now().UTC()
	}
	var out []LLMModel
	seen := map[string]bool{} // a model is indexed under several names
	for _, models := range s.modelsByName {
		for _, m := range models {
			if seen[m.ID] || at.Before(m.PublishedAt) || (m.RetiredAt != nil && !at.Before(*m.RetiredAt)) {
				continue
			}
			seen[m.ID] = true
			out = append(out, m)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Provider != out[j].Provider {
			return out[i].Provider < out[j].Provider
		}
		return out[i].Model < out[j].Model
	})
	return out
}

func (r *Registry) selectActiveModel(model string, at time.Time) (LLMModel, error) {
	s := r.value.Load()
	if s == nil {
		return LLMModel{}, ErrCatalogMiss
	}
	if at.IsZero() {
		at = time.Now().UTC()
	}
	models := s.modelsByName[normalizeModel(model)]
	current, err := selectModel(models, at.UTC())
	if errors.Is(err, ErrCatalogMiss) && len(models) > 0 {
		err = ErrCatalogInactive
	}
	if err != nil {
		return LLMModel{}, err
	}
	return current, nil
}

func CanonicalKey(name string) string {
	name = strings.TrimSpace(name)
	if name == "" {
		return ""
	}
	if !strings.Contains(name, ":") {
		return strings.ToUpper(name)
	}
	parts := strings.Split(name, ":")
	clean := parts[:0]
	for _, part := range parts {
		part = strings.ToUpper(strings.ReplaceAll(strings.TrimSpace(part), "-", "_"))
		if part != "" {
			clean = append(clean, part)
		}
	}
	return strings.Join(clean, "__")
}

func normalizeModel(model string) string { return strings.ToLower(strings.TrimSpace(model)) }

func active(from time.Time, to *time.Time, at time.Time) bool {
	return !at.Before(from) && (to == nil || at.Before(*to))
}

func selectModel(models []LLMModel, at time.Time) (LLMModel, error) {
	var selected LLMModel
	found := false
	for _, model := range models {
		if at.Before(model.PublishedAt) || (model.RetiredAt != nil && !at.Before(*model.RetiredAt)) {
			continue
		}
		if found {
			return LLMModel{}, ErrCatalogAmbiguous
		}
		selected, found = model, true
	}
	if !found {
		return LLMModel{}, ErrCatalogMiss
	}
	return selected, nil
}

func selectPricing(pricings []LLMModelPricing, at time.Time, promptTokens int) (LLMModelPricing, error) {
	var selected LLMModelPricing
	found, ambiguous := false, false
	for _, pricing := range pricings {
		if !active(pricing.EffectiveFrom, pricing.EffectiveTo, at) ||
			!activeUTCWindow(pricing.UTCActiveStart, pricing.UTCActiveEnd, at) ||
			!activePromptWindow(pricing.PromptTokensFrom, pricing.PromptTokensTo, promptTokens) {
			continue
		}
		rank := pricingTierRank(pricing.Tier)
		selectedRank := pricingTierRank(selected.Tier)
		if !found || rank > selectedRank {
			selected, found, ambiguous = pricing, true, false
			continue
		}
		if rank == selectedRank {
			ambiguous = true
		}
	}
	if !found {
		return LLMModelPricing{}, ErrCatalogMiss
	}
	if ambiguous {
		return LLMModelPricing{}, ErrCatalogAmbiguous
	}
	return selected, nil
}

func pricingTierRank(tier string) int {
	switch strings.ToUpper(strings.TrimSpace(tier)) {
	case "PEAK":
		return 2
	case "OFF_PEAK":
		return 1
	default:
		return 0
	}
}

func selectConversion(conversions []USDConversion, at time.Time) (USDConversion, error) {
	var selected USDConversion
	found := false
	for _, conversion := range conversions {
		if !active(conversion.EffectiveFrom, conversion.EffectiveTo, at) {
			continue
		}
		if found {
			return USDConversion{}, ErrCatalogAmbiguous
		}
		selected, found = conversion, true
	}
	if !found {
		return USDConversion{}, ErrCatalogMiss
	}
	return selected, nil
}

func selectCredit(credits []USDCredit, modelID string, at time.Time) (USDCredit, error) {
	var selected USDCredit
	found, ambiguous := false, false
	for _, credit := range credits {
		if !active(credit.EffectiveFrom, credit.EffectiveTo, at) ||
			(credit.ExclusiveToModelID != "" && credit.ExclusiveToModelID != modelID) {
			continue
		}
		specific := credit.ExclusiveToModelID == modelID
		selectedSpecific := selected.ExclusiveToModelID == modelID
		if !found || (specific && !selectedSpecific) {
			selected, found, ambiguous = credit, true, false
			continue
		}
		if specific == selectedSpecific {
			ambiguous = true
		}
	}
	if !found {
		return USDCredit{}, ErrCatalogMiss
	}
	if ambiguous {
		return USDCredit{}, ErrCatalogAmbiguous
	}
	return selected, nil
}

func inputPromptTokens(input PriceInput) int {
	n := input.PromptTokens + input.CacheReadTokens + input.CacheCreationTokens
	if n < 0 {
		return 0
	}
	return n
}

func activePromptWindow(from int, to *int, tokens int) bool {
	if from < 0 {
		from = 0
	}
	if tokens < from {
		return false
	}
	if to == nil {
		return true
	}
	return tokens < *to
}

func activeUTCWindow(start, end *time.Time, at time.Time) bool {
	if start == nil && end == nil {
		return true
	}
	if start == nil || end == nil {
		return false
	}
	second := secondOfDay(at.UTC())
	startSecond, endSecond := secondOfDay(*start), secondOfDay(*end)
	if startSecond < endSecond {
		return second >= startSecond && second < endSecond
	}
	return second >= startSecond || second < endSecond
}

func secondOfDay(value time.Time) int {
	return value.Hour()*60*60 + value.Minute()*60 + value.Second()
}

func mulDivRound(value, multiplier, divisor int64) int64 {
	return llmusage.MulDivRound(value, multiplier, divisor)
}

// creditsFromUSDCost converts priced USD cost into product credits using the
// active USD-per-credit revision (both at their respective scale factors).
func creditsFromUSDCost(costScaled int64, credit USDCredit) (creditsScaled, creditsScaleFactor int64) {
	creditsScaleFactor = credit.ScaleFactor
	if creditsScaleFactor <= 0 {
		creditsScaleFactor = 1_000_000
	}
	if costScaled <= 0 || credit.USDPerCreditScaled <= 0 {
		return 0, creditsScaleFactor
	}
	return mulDivRound(costScaled, creditsScaleFactor, credit.USDPerCreditScaled), creditsScaleFactor
}

func priceTokens(tokens int, rateScaled, scaleFactor int64) int64 {
	// CPM is major currency units per one million tokens. Because CostScaled is
	// millionths of a major unit, those two factors cancel. Divide only once so
	// sub-micro CPM values can still accumulate at higher token volumes.
	return mulDivRound(int64(tokens), rateScaled, scaleFactor)
}
