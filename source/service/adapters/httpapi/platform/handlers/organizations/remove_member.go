package organizations

import (
	"net/http"

	"naokiagents/service/adapters/httpapi/platform/internal/requestscope"
	"naokiagents/service/adapters/httpapi/platform/internal/usecasehttperr"
	removeorganizationmember "naokiagents/service/core/application/usecases/organizations/resources/members/remove"
	"naokiagents/service/infrastructure/di"
)

func (h *Handler) RemoveMember(w http.ResponseWriter, r *http.Request) {
	scope, err := requestscope.Get(r.Context())
	if err != nil {
		requestscope.WriteMissingScope(w)
		return
	}

	uc := di.MustGet[*removeorganizationmember.UseCase](scope)
	accountID := r.PathValue("accountId")

	_, err = uc.Execute(r.Context(), removeorganizationmember.Command{
		AccountID: accountID,
	})
	if err != nil {
		usecasehttperr.WriteUseCaseError(w, err, "remove member")
		return
	}

	w.WriteHeader(http.StatusNoContent)
}
