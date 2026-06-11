package unlinkskill_test

import (
	"naokiagents/service/core/application/interfaces"
	uc "naokiagents/service/core/application/usecases/organizations/resources/agents/unlinkskill"
	"testing"
)

func TestUseCase_ImplementsContract(t *testing.T) {
	var _ interfaces.UseCase[uc.Command, uc.Response] = (*uc.UseCase)(nil)
}
