package internalops_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"naokiagents/service/adapters/httpapi/platform/handlers/internalops"
	"naokiagents/service/core/application/library/memory/knowledge"
	"naokiagents/service/core/domain/memory"
)

type listerFunc func(context.Context) ([]memory.PlatformProposal, error)

func (f listerFunc) ListProposals(ctx context.Context) ([]memory.PlatformProposal, error) {
	return f(ctx)
}

func noReload(context.Context) error { return nil }

func proposed(tags ...string) memory.PlatformProposal {
	return memory.PlatformProposal{
		Note: memory.PlatformNote{
			SourceKey: memory.ProposalSourceKey(tags), Kind: memory.PlatformRecipe, Visibility: memory.VisibilityPrivate,
			Audience: []string{"naokifile"}, Tags: tags, Title: "Bind the dev server", Body: "RUN: npm run dev -- --host 0.0.0.0",
			Status: memory.PlatformProposed,
		},
		Evidence: memory.PromotionEvidence{Orgs: 2, Repositories: 2, Helpful: 5},
	}
}

func getProposals(h *internalops.Handler, secret string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodGet, "/internal/memory/proposals", nil)
	if secret != "" {
		req.Header.Set(internalops.ReloadSecretHeader, secret)
	}
	rec := httptest.NewRecorder()
	h.MemoryProposals(rec, req)
	return rec
}

func TestMemoryProposalsIsGuardedLikeTheReload(t *testing.T) {
	called := false
	lister := listerFunc(func(context.Context) ([]memory.PlatformProposal, error) { called = true; return nil, nil })

	off := internalops.NewHandler(internalops.ReloadFunc(noReload), "").WithProposals(lister)
	if rec := getProposals(off, "anything"); rec.Code != http.StatusNotFound {
		t.Fatalf("no boot secret: status=%d", rec.Code)
	}
	on := internalops.NewHandler(internalops.ReloadFunc(noReload), "s3cret").WithProposals(lister)
	if rec := getProposals(on, "wrong"); rec.Code != http.StatusUnauthorized {
		t.Fatalf("wrong secret: status=%d", rec.Code)
	}
	if rec := getProposals(on, ""); rec.Code != http.StatusUnauthorized {
		t.Fatalf("missing secret: status=%d", rec.Code)
	}
	if called {
		t.Fatal("lister reached without the secret")
	}
	unwired := internalops.NewHandler(internalops.ReloadFunc(noReload), "s3cret")
	if rec := getProposals(unwired, "s3cret"); rec.Code != http.StatusNotFound {
		t.Fatalf("no lister: status=%d", rec.Code)
	}
}

func TestMemoryProposalsRendersSeedFiles(t *testing.T) {
	a, b := proposed("node", "vite"), proposed("ruby")
	b.Note.Title = "bad\ntitle" // cannot be written as a seed; skipped, not fatal
	h := internalops.NewHandler(internalops.ReloadFunc(noReload), "s3cret").WithProposals(
		listerFunc(func(context.Context) ([]memory.PlatformProposal, error) { return []memory.PlatformProposal{a, b}, nil }))
	rec := getProposals(h, "s3cret")
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body)
	}
	var body struct {
		Proposals []knowledge.ProposalFile `json:"proposals"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if len(body.Proposals) != 1 {
		t.Fatalf("proposals = %+v", body.Proposals)
	}
	f := body.Proposals[0]
	n, key, err := knowledge.Parse(f.Path, f.Content)
	if err != nil || key != a.Note.SourceKey || n.SourceKey != a.Note.SourceKey || n.Title != a.Note.Title || f.Evidence != a.Evidence {
		t.Fatalf("parsed %+v key=%q err=%v file=%+v", n, key, err, f)
	}
}

func TestMemoryProposalsReportsListFailure(t *testing.T) {
	h := internalops.NewHandler(internalops.ReloadFunc(noReload), "s3cret").WithProposals(
		listerFunc(func(context.Context) ([]memory.PlatformProposal, error) { return nil, errors.New("db down") }))
	if rec := getProposals(h, "s3cret"); rec.Code != http.StatusInternalServerError {
		t.Fatalf("status=%d", rec.Code)
	}
}
