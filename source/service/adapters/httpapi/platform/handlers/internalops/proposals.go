package internalops

import (
	"context"
	"log"
	"net/http"

	"naokiagents/service/adapters/httpapi/platform/internal/httputil"
	"naokiagents/service/core/application/library/memory/knowledge"
	"naokiagents/service/core/domain/memory"
)

// ProposalLister lists PROPOSED platform notes. It is maintenance-only and
// reaches this handler alone, behind the internal operations secret.
type ProposalLister interface {
	ListProposals(ctx context.Context) ([]memory.PlatformProposal, error)
}

// WithProposals serves GET /internal/memory/proposals from lister. Without
// it the route answers 404.
func (h *Handler) WithProposals(lister ProposalLister) *Handler {
	h.proposals = lister
	return h
}

type proposalsResponse struct {
	Proposals []knowledge.ProposalFile `json:"proposals"`
}

// MemoryProposals returns every platform proposal rendered as a seed file,
// ready to commit; how an operator turns them into a PR is documented in the
// knowledge package. Guarded exactly like the appvars reload.
func (h *Handler) MemoryProposals(w http.ResponseWriter, r *http.Request) {
	if !h.authorize(w, r) {
		return
	}
	if h.proposals == nil {
		http.NotFound(w, r)
		return
	}
	list, err := h.proposals.ListProposals(r.Context())
	if err != nil {
		log.Printf("internalops: list memory proposals: %v", err)
		http.Error(w, "list failed", http.StatusInternalServerError)
		return
	}
	out := proposalsResponse{Proposals: make([]knowledge.ProposalFile, 0, len(list))}
	for _, p := range list {
		f, err := knowledge.RenderProposal(p)
		if err != nil {
			// One unrenderable row must not hide the others; it stays in the table.
			log.Printf("internalops: render memory proposal: %v", err)
			continue
		}
		out.Proposals = append(out.Proposals, f)
	}
	httputil.WriteJSON(w, http.StatusOK, out)
}
