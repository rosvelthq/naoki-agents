package internalops

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"log"
	"net/http"
	"strings"
)

const ReloadSecretHeader = "X-Appvars-Reload-Secret"

type Reloader interface {
	Reload(context.Context) error
}

type ReloadFunc func(context.Context) error

func (f ReloadFunc) Reload(ctx context.Context) error { return f(ctx) }

type Handler struct {
	reloader  Reloader
	secret    string
	proposals ProposalLister
}

func NewHandler(reloader Reloader, secret string) *Handler {
	if reloader == nil {
		panic("internalops: reloader is required")
	}
	return &Handler{
		reloader: reloader, secret: strings.TrimSpace(secret),
	}
}

func (h *Handler) ReloadAppvars(w http.ResponseWriter, r *http.Request) {
	if !h.authorize(w, r) {
		return
	}
	if err := h.reloader.Reload(r.Context()); err != nil {
		log.Printf("internalops: reload appvars: %v", err)
		http.Error(w, "reload failed", http.StatusInternalServerError)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) authorize(w http.ResponseWriter, r *http.Request) bool {
	if h.secret == "" {
		http.NotFound(w, r)
		return false
	}
	if !secretEqual(h.secret, strings.TrimSpace(r.Header.Get(ReloadSecretHeader))) {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return false
	}
	return true
}

func secretEqual(want, got string) bool {
	wantHash := sha256.Sum256([]byte(want))
	gotHash := sha256.Sum256([]byte(got))
	return subtle.ConstantTimeCompare(wantHash[:], gotHash[:]) == 1
}
