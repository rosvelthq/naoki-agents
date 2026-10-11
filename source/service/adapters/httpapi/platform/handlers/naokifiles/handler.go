package naokifiles

import (
	"errors"
	"net/http"

	"naokiagents/service/adapters/httpapi/platform/internal/authctx"
	"naokiagents/service/adapters/httpapi/platform/internal/httputil"
	"naokiagents/service/adapters/httpapi/platform/internal/requestscope"
	"naokiagents/service/core/application/interfaces"
	cancelevaluation "naokiagents/service/core/application/usecases/workspace/capabilities/naokifile/cancelevaluation"
	requestevaluation "naokiagents/service/core/application/usecases/workspace/capabilities/naokifile/requestevaluation"
	validate "naokiagents/service/core/application/usecases/workspace/capabilities/naokifile/validate"
	deletedraft "naokiagents/service/core/application/usecases/workspace/resources/drafts/delete"
	upsertdraft "naokiagents/service/core/application/usecases/workspace/resources/drafts/upsert"
	getevaluation "naokiagents/service/core/application/usecases/workspace/resources/evaluations/get"
	listevaluations "naokiagents/service/core/application/usecases/workspace/resources/evaluations/list"
	getnaokifile "naokiagents/service/core/application/usecases/workspace/resources/naokifiles/get"
	acceptproposal "naokiagents/service/core/application/usecases/workspace/resources/proposals/accept"
	rejectproposal "naokiagents/service/core/application/usecases/workspace/resources/proposals/reject"
	"naokiagents/service/core/domain/naokifile"
	"naokiagents/service/core/ports/input"
	"naokiagents/service/infrastructure/di"
)

type Handler struct{}

func NewHandler() *Handler { return &Handler{} }

func orgID(r *http.Request) (string, bool) {
	scope, err := requestscope.Get(r.Context())
	if err != nil {
		return "", false
	}
	return di.MustGet[input.CurrentOrganization](scope).ID(), true
}

func writeErr(w http.ResponseWriter, err error, fallback int) {
	code := fallback
	if errors.Is(err, naokifile.ErrRevisionConflict) {
		code = http.StatusConflict
	}
	httputil.WriteError(w, code, err.Error())
}

func (h *Handler) GetSnapshot(w http.ResponseWriter, r *http.Request) {
	scope, err := requestscope.Get(r.Context())
	if err != nil {
		requestscope.WriteMissingScope(w)
		return
	}
	oid, ok := orgID(r)
	if !ok {
		requestscope.WriteMissingScope(w)
		return
	}
	uc := di.MustGet[*getnaokifile.UseCase](scope)
	resp, err := uc.Execute(r.Context(), getnaokifile.Command{
		NaokifileScope: interfaces.NaokifileScope{
			OrganizationID: oid,
			ProjectID:      r.PathValue("projectId"),
			RepositoryID:   r.PathValue("repositoryId"),
		},
	})
	if err != nil {
		writeErr(w, err, http.StatusInternalServerError)
		return
	}
	httputil.WriteJSON(w, http.StatusOK, snapshotDTO(resp.Snapshot, r.PathValue("projectId"), r.PathValue("repositoryId"), resolveCapabilities(r, r.PathValue("projectId"))))
}

func (h *Handler) Validate(w http.ResponseWriter, r *http.Request) {
	scope, err := requestscope.Get(r.Context())
	if err != nil {
		requestscope.WriteMissingScope(w)
		return
	}
	var req validateRequest
	if err := httputil.DecodeBody(r, &req); err != nil {
		httputil.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}
	uc := di.MustGet[*validate.UseCase](scope)
	resp, err := uc.Execute(r.Context(), validate.Command{Content: []byte(req.Content)})
	if err != nil {
		writeErr(w, err, http.StatusBadRequest)
		return
	}
	var normalized *string
	if len(resp.NormalizedContent) > 0 {
		s := string(resp.NormalizedContent)
		normalized = &s
	}
	httputil.WriteJSON(w, http.StatusOK, validateResponse{
		Valid:              resp.Valid,
		NormalizedContent:  normalized,
		DocumentHash:       nullIfEmpty(resp.DocumentHash),
		ImageFingerprint:   nullIfEmpty(resp.ImageFingerprint),
		Diagnostics:        []diagnosticDTO{},
	})
}

func (h *Handler) UpsertDraft(w http.ResponseWriter, r *http.Request) {
	scope, err := requestscope.Get(r.Context())
	if err != nil {
		requestscope.WriteMissingScope(w)
		return
	}
	oid, ok := orgID(r)
	if !ok {
		requestscope.WriteMissingScope(w)
		return
	}
	acct, _ := authctx.AccountFromContext(r.Context())
	var req upsertDraftRequest
	if err := httputil.DecodeBody(r, &req); err != nil {
		httputil.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}
	authorID := ""
	if acct != nil {
		authorID = acct.ID
	}
	uc := di.MustGet[*upsertdraft.UseCase](scope)
	resp, err := uc.Execute(r.Context(), upsertdraft.Command{
		NaokifileSaveDraftRequest: interfaces.NaokifileSaveDraftRequest{
			Scope: interfaces.NaokifileScope{
				OrganizationID: oid,
				ProjectID:      r.PathValue("projectId"),
				RepositoryID:   r.PathValue("repositoryId"),
			},
			Content:             []byte(req.Content),
			ExpectedHeadVersion: req.ExpectedHeadVersion,
			BaseBranch:          req.BaseBranch,
			BaseCommitSHA:       req.BaseCommitSHA,
			AuthorKind:          naokifile.AuthorKindAccount,
			AuthorID:            authorID,
			IdempotencyKey:      req.IdempotencyKey,
		},
	})
	if err != nil {
		writeErr(w, err, http.StatusBadRequest)
		return
	}
	httputil.WriteJSON(w, http.StatusOK, snapshotDTO(resp.Snapshot, r.PathValue("projectId"), r.PathValue("repositoryId"), resolveCapabilities(r, r.PathValue("projectId"))))
}

func (h *Handler) DeleteDraft(w http.ResponseWriter, r *http.Request) {
	scope, err := requestscope.Get(r.Context())
	if err != nil {
		requestscope.WriteMissingScope(w)
		return
	}
	oid, ok := orgID(r)
	if !ok {
		requestscope.WriteMissingScope(w)
		return
	}
	var req deleteDraftRequest
	_ = httputil.DecodeBody(r, &req)
	uc := di.MustGet[*deletedraft.UseCase](scope)
	resp, err := uc.Execute(r.Context(), deletedraft.Command{
		NaokifileDiscardDraftRequest: interfaces.NaokifileDiscardDraftRequest{
			Scope: interfaces.NaokifileScope{
				OrganizationID: oid,
				ProjectID:      r.PathValue("projectId"),
				RepositoryID:   r.PathValue("repositoryId"),
			},
			ExpectedHeadVersion: req.ExpectedHeadVersion,
		},
	})
	if err != nil {
		writeErr(w, err, http.StatusConflict)
		return
	}
	httputil.WriteJSON(w, http.StatusOK, snapshotDTO(resp.Snapshot, r.PathValue("projectId"), r.PathValue("repositoryId"), resolveCapabilities(r, r.PathValue("projectId"))))
}

func (h *Handler) CreateEvaluation(w http.ResponseWriter, r *http.Request) {
	scope, err := requestscope.Get(r.Context())
	if err != nil {
		requestscope.WriteMissingScope(w)
		return
	}
	oid, ok := orgID(r)
	if !ok {
		requestscope.WriteMissingScope(w)
		return
	}
	acct, _ := authctx.AccountFromContext(r.Context())
	var req createEvaluationRequest
	if err := httputil.DecodeBody(r, &req); err != nil {
		httputil.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}
	accountID := ""
	if acct != nil {
		accountID = acct.ID
	}
	uc := di.MustGet[*requestevaluation.UseCase](scope)
	resp, err := uc.Execute(r.Context(), requestevaluation.Command{
		OrganizationID:       oid,
		ProjectID:            r.PathValue("projectId"),
		RepositoryID:         r.PathValue("repositoryId"),
		RevisionID:           req.RevisionID,
		Operation:            naokifile.Operation(req.Operation),
		IdempotencyKey:       req.IdempotencyKey,
		RequestedByAccountID: accountID,
	})
	if err != nil {
		writeErr(w, err, http.StatusBadRequest)
		return
	}
	httputil.WriteJSON(w, http.StatusAccepted, evaluationDTO(resp.Evaluation))
}

func (h *Handler) GetEvaluation(w http.ResponseWriter, r *http.Request) {
	scope, err := requestscope.Get(r.Context())
	if err != nil {
		requestscope.WriteMissingScope(w)
		return
	}
	oid, ok := orgID(r)
	if !ok {
		requestscope.WriteMissingScope(w)
		return
	}
	uc := di.MustGet[*getevaluation.UseCase](scope)
	resp, err := uc.Execute(r.Context(), getevaluation.Command{
		NaokifileScope: interfaces.NaokifileScope{
			OrganizationID: oid,
			ProjectID:      r.PathValue("projectId"),
			RepositoryID:   r.PathValue("repositoryId"),
		},
		EvaluationID: r.PathValue("evaluationId"),
	})
	if err != nil {
		writeErr(w, err, http.StatusInternalServerError)
		return
	}
	httputil.WriteJSON(w, http.StatusOK, evaluationDetailDTO(resp.Evaluation))
}

func (h *Handler) ListEvaluations(w http.ResponseWriter, r *http.Request) {
	scope, err := requestscope.Get(r.Context())
	if err != nil {
		requestscope.WriteMissingScope(w)
		return
	}
	oid, ok := orgID(r)
	if !ok {
		requestscope.WriteMissingScope(w)
		return
	}
	uc := di.MustGet[*listevaluations.UseCase](scope)
	resp, err := uc.Execute(r.Context(), listevaluations.Command{
		NaokifileScope: interfaces.NaokifileScope{
			OrganizationID: oid,
			ProjectID:      r.PathValue("projectId"),
			RepositoryID:   r.PathValue("repositoryId"),
		},
	})
	if err != nil {
		writeErr(w, err, http.StatusInternalServerError)
		return
	}
	out := make([]evaluationDTOType, 0, len(resp.Evaluations))
	for i := range resp.Evaluations {
		out = append(out, evaluationDTO(&resp.Evaluations[i]))
	}
	httputil.WriteJSON(w, http.StatusOK, map[string]any{"evaluations": out})
}

func (h *Handler) CancelEvaluation(w http.ResponseWriter, r *http.Request) {
	scope, err := requestscope.Get(r.Context())
	if err != nil {
		requestscope.WriteMissingScope(w)
		return
	}
	oid, ok := orgID(r)
	if !ok {
		requestscope.WriteMissingScope(w)
		return
	}
	uc := di.MustGet[*cancelevaluation.UseCase](scope)
	resp, err := uc.Execute(r.Context(), cancelevaluation.Command{
		NaokifileOperationRequest: interfaces.NaokifileOperationRequest{
			Scope: interfaces.NaokifileScope{
				OrganizationID: oid,
				ProjectID:      r.PathValue("projectId"),
				RepositoryID:   r.PathValue("repositoryId"),
			},
			EvaluationID: r.PathValue("evaluationId"),
		},
	})
	if err != nil {
		writeErr(w, err, http.StatusBadRequest)
		return
	}
	httputil.WriteJSON(w, http.StatusOK, evaluationDTO(resp.Outcome.Evaluation))
}

func (h *Handler) AcceptProposal(w http.ResponseWriter, r *http.Request) {
	scope, err := requestscope.Get(r.Context())
	if err != nil {
		requestscope.WriteMissingScope(w)
		return
	}
	oid, ok := orgID(r)
	if !ok {
		requestscope.WriteMissingScope(w)
		return
	}
	acct, _ := authctx.AccountFromContext(r.Context())
	var req proposalDecisionRequest
	_ = httputil.DecodeBody(r, &req)
	accountID := ""
	if acct != nil {
		accountID = acct.ID
	}
	uc := di.MustGet[*acceptproposal.UseCase](scope)
	resp, err := uc.Execute(r.Context(), acceptproposal.Command{
		NaokifileProposalDecisionRequest: interfaces.NaokifileProposalDecisionRequest{
			Scope: interfaces.NaokifileScope{
				OrganizationID: oid,
				ProjectID:      r.PathValue("projectId"),
				RepositoryID:   r.PathValue("repositoryId"),
			},
			RevisionID:          r.PathValue("revisionId"),
			ExpectedHeadVersion: req.ExpectedHeadVersion,
			AccountID:           accountID,
		},
	})
	if err != nil {
		writeErr(w, err, http.StatusConflict)
		return
	}
	httputil.WriteJSON(w, http.StatusOK, snapshotDTO(resp.Snapshot, r.PathValue("projectId"), r.PathValue("repositoryId"), resolveCapabilities(r, r.PathValue("projectId"))))
}

func (h *Handler) RejectProposal(w http.ResponseWriter, r *http.Request) {
	scope, err := requestscope.Get(r.Context())
	if err != nil {
		requestscope.WriteMissingScope(w)
		return
	}
	oid, ok := orgID(r)
	if !ok {
		requestscope.WriteMissingScope(w)
		return
	}
	acct, _ := authctx.AccountFromContext(r.Context())
	var req proposalDecisionRequest
	_ = httputil.DecodeBody(r, &req)
	accountID := ""
	if acct != nil {
		accountID = acct.ID
	}
	uc := di.MustGet[*rejectproposal.UseCase](scope)
	resp, err := uc.Execute(r.Context(), rejectproposal.Command{
		NaokifileProposalDecisionRequest: interfaces.NaokifileProposalDecisionRequest{
			Scope: interfaces.NaokifileScope{
				OrganizationID: oid,
				ProjectID:      r.PathValue("projectId"),
				RepositoryID:   r.PathValue("repositoryId"),
			},
			RevisionID:          r.PathValue("revisionId"),
			ExpectedHeadVersion: req.ExpectedHeadVersion,
			AccountID:           accountID,
		},
	})
	if err != nil {
		writeErr(w, err, http.StatusConflict)
		return
	}
	httputil.WriteJSON(w, http.StatusOK, map[string]any{
		"revision_id":    resp.Revision.ID,
		"proposal_state": resp.Revision.ProposalState,
	})
}
