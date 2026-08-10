package environments

import (
	"maps"
	"strings"
)

// Canonical NKI__META__* keys injected into ticket environment containers.
// Sugar forms (FlattenNkiSugar): nki.meta.ticket_id, nki.meta.branch_base,
// nki.meta.branch_head.
const (
	MetaEnvTicketID   = "NKI__META__TICKET_ID"
	MetaEnvBranchBase = "NKI__META__BRANCH_BASE"
	MetaEnvBranchHead = "NKI__META__BRANCH_HEAD"
)

// MetaEnvInput is ticket-scoped identity useful to the client workload
// (naming external resources, comparing/merging git). Not control-plane UUIDs.
type MetaEnvInput struct {
	TicketID   string
	BranchBase string
	BranchHead string
}

// ApplyMetaEnv injects NKI__META__* into env for a ticket-backed boot.
// Without a ticket id it writes nothing (nkfile / local). Existing keys win
// (overlay / vault) — never overwrite.
func ApplyMetaEnv(env map[string]string, in MetaEnvInput) {
	if env == nil {
		return
	}
	ticketID := strings.TrimSpace(in.TicketID)
	if ticketID == "" {
		return
	}
	setIfAbsent(env, MetaEnvTicketID, ticketID)
	setIfAbsent(env, MetaEnvBranchBase, strings.TrimSpace(in.BranchBase))
	setIfAbsent(env, MetaEnvBranchHead, strings.TrimSpace(in.BranchHead))
}

// EnvValuesWithMeta returns a copy of base with META keys applied for NAOKIFILE
// script interpolation (shellsteps only sees EnvValues/SecretValues — unknown
// ${VAR} tokens are replaced with empty, not deferred to the container env).
func EnvValuesWithMeta(base map[string]string, in MetaEnvInput) map[string]string {
	out := maps.Clone(base)
	if out == nil {
		out = map[string]string{}
	}
	ApplyMetaEnv(out, in)
	return out
}

func setIfAbsent(env map[string]string, key, value string) {
	if value == "" {
		return
	}
	if _, exists := env[key]; exists {
		return
	}
	env[key] = value
}
