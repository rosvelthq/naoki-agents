package create_test

import (
	"naokiagents/service/core/application/interfaces"
	uc "naokiagents/service/core/application/usecases/organizations/resources/directives/create"
	"testing"
)

func TestUseCase_ImplementsContract(t *testing.T) {
	var _ interfaces.UseCase[uc.Command, uc.Response] = (*uc.UseCase)(nil)
}
