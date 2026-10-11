package naokifiles

import (
	"time"

	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/domain/naokifile"
	"naokiagents/service/core/ports/output"
)

type validateRequest struct {
	Content       string `json:"content"`
	BaseCommitSHA string `json:"base_commit_sha"`
}

type validateResponse struct {
	Valid             bool            `json:"valid"`
	NormalizedContent *string         `json:"normalized_content"`
	DocumentHash      *string         `json:"document_hash"`
	ImageFingerprint  *string         `json:"image_fingerprint"`
	Diagnostics       []diagnosticDTO `json:"diagnostics"`
}

type diagnosticDTO struct {
	Code     string `json:"code"`
	Severity string `json:"severity"`
	Path     string `json:"path"`
	Message  string `json:"message"`
	Line     int    `json:"line,omitempty"`
	Column   int    `json:"column,omitempty"`
}

type upsertDraftRequest struct {
	Content             string `json:"content"`
	IdempotencyKey      string `json:"idempotency_key"`
	ExpectedHeadVersion int64  `json:"expected_head_version"`
	BaseBranch          string `json:"base_branch"`
	BaseCommitSHA       string `json:"base_commit_sha"`
}

type deleteDraftRequest struct {
	ExpectedHeadVersion int64 `json:"expected_head_version"`
}

type createEvaluationRequest struct {
	RevisionID          string `json:"revision_id"`
	IdempotencyKey      string `json:"idempotency_key"`
	Operation           string `json:"operation"`
	ExpectedHeadVersion int64  `json:"expected_head_version"`
}

type proposalDecisionRequest struct {
	ExpectedHeadVersion int64 `json:"expected_head_version"`
}

type evaluationDTOType struct {
	ID         string  `json:"id"`
	RevisionID string  `json:"revision_id,omitempty"`
	Operation  string  `json:"operation"`
	State      string  `json:"state"`
	Phase      string  `json:"phase,omitempty"`
	Sequence   int64   `json:"sequence,omitempty"`
	CreatedAt  string  `json:"created_at,omitempty"`
	StartedAt  *string `json:"started_at"`
	FinishedAt *string `json:"finished_at"`
	// Failure detail, so the Lab console can say why instead of just FAILED.
	ErrorCode    string `json:"error_code,omitempty"`
	ErrorSummary string `json:"error_summary,omitempty"`
	// LogTail is only filled by the single-evaluation view — up to 16 KiB per
	// row would bloat a list response.
	LogTail string `json:"log_tail,omitempty"`
}

func nullIfEmpty(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

func snapshotDTO(snap interfaces.NaokifileSnapshot, projectID, repositoryID string, caps labCapabilities) map[string]any {
	operations := snap.Operations
	if operations == nil {
		operations = []string{}
	}
	scripts := snap.Scripts
	if scripts == nil {
		scripts = []string{}
	}
	runnable := snap.RunnableOperations
	if runnable == nil {
		runnable = []string{}
	}
	out := map[string]any{
		"project_id":    projectID,
		"repository_id": repositoryID,
		"readiness": map[string]any{
			"overall":         "MISSING",
			"document":        "MISSING",
			"image":           "MISSING",
			"smoke":           "NOT_CONFIGURED",
			"required_action": "CREATE_DRAFT",
		},
		"capabilities": map[string]any{
			"can_write":    caps.Write,
			"can_evaluate": caps.Evaluate,
			"can_chat":     caps.Chat,
			// Both must hold: the permission to publish and a revision that would
			// actually pass the promote gate.
			"can_promote": caps.Promote && snap.Promotable,
			// operations is what the document declares; runnable_operations is
			// what the pipeline can execute. The Lab must gate on the second.
			"operations":          operations,
			"runnable_operations": runnable,
			"scripts":             scripts,
		},
	}
	switch {
	case !caps.Promote:
		out["promotion_blocked_reason"] = "You do not have permission to publish in this project."
	case snap.PromotionBlockedReason != "":
		out["promotion_blocked_reason"] = snap.PromotionBlockedReason
	}
	if snap.Repository != nil && snap.Repository.FullName != "" {
		out["repository"] = map[string]any{
			"full_name":       snap.Repository.FullName,
			"provider":        snap.Repository.Provider,
			"branch":          snap.Repository.Branch,
			"head_commit_sha": snap.Repository.HeadCommitSHA,
		}
	}
	if snap.Head != nil {
		out["head"] = map[string]any{
			"revision_id": snap.Head.HeadRevisionID,
			"version":     snap.Head.Version,
		}
		if snap.Head.HeadRevisionID != "" {
			overall, action := "DRAFT", "EVALUATE"
			image := "MISSING"
			if snap.Promotable && caps.Promote {
				// The gate that governs Publish passed: say so, or the rail keeps
				// telling the user to evaluate something already evaluated.
				overall, action, image = "READY", "NONE", "READY"
			}
			out["readiness"] = map[string]any{
				"overall":         overall,
				"document":        "VALID",
				"image":           image,
				"smoke":           "NOT_CONFIGURED",
				"required_action": action,
			}
		}
	}
	// base is the committed NAOKIFILE, always reported when it exists so the
	// Lab can diff a draft against the repository without a second request.
	if snap.BlobFound {
		out["base"] = map[string]any{
			"authored_content": string(snap.BlobContent),
			"branch":           snap.BlobBranch,
			"base_commit_sha":  snap.BlobCommitSHA,
			"document_hash":    snap.BlobContentHash,
		}
	}
	if snap.Revision != nil {
		out["effective"] = map[string]any{
			"source_kind":        snap.Revision.SourceKind,
			"revision_id":        snap.Revision.ID,
			"document_hash":      snap.Revision.DocumentHash,
			"authored_content":   string(snap.Revision.AuthoredContent),
			"normalized_content": string(snap.Revision.NormalizedContent),
			"base_commit_sha":    snap.Revision.BaseCommitSHA,
			"created_at":         snap.Revision.CreatedAt.Format(time.RFC3339),
		}
		return out
	}
	if snap.BlobFound {
		out["effective"] = map[string]any{
			"source_kind":      "REPO_BLOB",
			"authored_content": string(snap.BlobContent),
			"base_commit_sha":  snap.BlobCommitSHA,
			"document_hash":    snap.BlobContentHash,
		}
		out["readiness"] = map[string]any{
			"overall":         "STALE",
			"document":        "VALID",
			"image":           "MISSING",
			"smoke":           "NOT_CONFIGURED",
			"required_action": "EVALUATE",
		}
	}
	return out
}

func promotionDTO(p *output.NaokifilePromotion) map[string]any {
	if p == nil {
		return map[string]any{}
	}
	out := map[string]any{
		"id":              p.ID,
		"revision_id":     p.RevisionID,
		"document_hash":   p.DocumentHash,
		"base_branch":     p.BaseBranch,
		"base_commit_sha": p.BaseCommitSHA,
		"head_branch":     p.HeadBranch,
		"state":           p.State,
		"provider":        p.Provider,
	}
	if p.CommitSHA != "" {
		out["commit_sha"] = p.CommitSHA
	}
	if p.PullRequestURL != "" {
		out["pull_request_url"] = p.PullRequestURL
	}
	if p.PullRequestNumber != nil {
		out["pull_request_number"] = *p.PullRequestNumber
	}
	if p.ErrorCode != "" {
		out["error_code"] = p.ErrorCode
	}
	if p.ReviewTicketID != "" {
		out["review_ticket_id"] = p.ReviewTicketID
	}
	return out
}

// evaluationDetailDTO is the single-evaluation view: the list shape plus the
// smoke log tail that explains a failure.
func evaluationDetailDTO(ev *naokifile.Evaluation) evaluationDTOType {
	out := evaluationDTO(ev)
	if ev != nil {
		out.LogTail = ev.LogTail
	}
	return out
}

func evaluationDTO(ev *naokifile.Evaluation) evaluationDTOType {
	if ev == nil {
		return evaluationDTOType{}
	}
	out := evaluationDTOType{
		ID:           ev.ID,
		RevisionID:   ev.RevisionID,
		Operation:    string(ev.Operation),
		State:        string(ev.State),
		Phase:        string(ev.Phase),
		Sequence:     ev.Sequence,
		CreatedAt:    ev.CreatedAt.Format(time.RFC3339),
		ErrorCode:    ev.ErrorCode,
		ErrorSummary: ev.ErrorSummary,
	}
	if ev.StartedAt != nil {
		s := ev.StartedAt.Format(time.RFC3339)
		out.StartedAt = &s
	}
	if ev.FinishedAt != nil {
		s := ev.FinishedAt.Format(time.RFC3339)
		out.FinishedAt = &s
	}
	return out
}
