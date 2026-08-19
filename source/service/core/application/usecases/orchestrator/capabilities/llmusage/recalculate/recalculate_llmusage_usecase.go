package recalculate

import (
	"errors"

	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/ports/output"
)

var (
	ErrInvalidCommand   = errors.New("invalid llm usage recalculation command")
	ErrCatalogMiss      = errors.New("llm usage pricing catalog miss")
	ErrCatalogAmbiguous = errors.New("llm usage pricing catalog is ambiguous")
)

type UseCase struct {
	repository output.LLMUsageRecalculationRepository
	pricing    output.LLMPricingCatalog
}

func NewUseCase(repository output.LLMUsageRecalculationRepository, pricing output.LLMPricingCatalog) *UseCase {
	if repository == nil || pricing == nil {
		panic("recalculate_llmusage: repository and pricing catalog are required")
	}
	return &UseCase{repository: repository, pricing: pricing}
}

var _ interfaces.UseCase[Command, Response] = (*UseCase)(nil)
