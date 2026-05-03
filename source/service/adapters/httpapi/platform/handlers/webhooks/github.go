package webhooks

import (
	"log"
	"net/http"
	"strconv"

	gh "github.com/google/go-github/v68/github"

	"naokiagents/service/adapters/httpapi/platform/internal/httputil"
	installationevent "naokiagents/service/core/application/usecases/integrations/github/webhooks/installationevent"
	issuecommentevent "naokiagents/service/core/application/usecases/integrations/github/webhooks/issuecommentevent"
	pullrequestevent "naokiagents/service/core/application/usecases/integrations/github/webhooks/pullrequestevent"
	pullrequestreviewcommentevent "naokiagents/service/core/application/usecases/integrations/github/webhooks/pullrequestreviewcommentevent"
	pullrequestreviewevent "naokiagents/service/core/application/usecases/integrations/github/webhooks/pullrequestreviewevent"
	pushevent "naokiagents/service/core/application/usecases/integrations/github/webhooks/pushevent"
	"naokiagents/service/core/domain/vcs"
)

// GitHub handles POST /webhooks/github.
//
// Signature verification (X-Hub-Signature-256) gates all dispatch — the handler
// rejects unsigned or wrongly-signed payloads with 401.
//
// Dispatched events:
//   - installation: lifecycle (created/suspend/unsuspend/deleted/...) is
//     upserted into vcs_installations. The repositories field on the payload
//     is intentionally ignored — Naoki does not maintain a repos cache; repo
//     discovery happens via per-user OAuth at request time (plan 07).
//   - installation_repositories: acknowledged with 200, no DB writes. There is
//     no cache to invalidate; if execution code ever needs the current repo
//     list it queries GitHub on demand.
//   - pull_request, pull_request_review, pull_request_review_comment,
//     issue_comment: forwarded to the corresponding use case (no-ops today).
//   - push: enqueued for a background worker (stub logging today); IP-187 adds
//     agent behavior. Other webhook use cases remain no-ops; see IP-195/196/198/190.
//     Unknown sub-actions still return 200
//     so GitHub stops retrying.
//
// Idempotency: vcs_installations.Upsert is convergent on (provider, installation_rid),
// so GitHub re-deliveries with the same X-GitHub-Delivery yield the same DB
// state. We do not dedupe by delivery id.
//
// Payloads are intentionally NOT logged — they include user-identifying info
// and large repository lists. Only event metadata lands in logs.
func (h *Handler) GitHub(w http.ResponseWriter, r *http.Request) {
	payload, err := gh.ValidatePayload(r, h.githubSecret)
	if err != nil {
		httputil.WriteError(w, http.StatusUnauthorized, "invalid webhook signature")
		return
	}

	eventType := gh.WebHookType(r)
	deliveryID := gh.DeliveryID(r)

	event, err := gh.ParseWebHook(eventType, payload)
	if err != nil {
		log.Printf("webhook: parse failed event=%s delivery=%s err=%v", eventType, deliveryID, err)
		httputil.WriteError(w, http.StatusBadRequest, "could not parse webhook payload")
		return
	}

	switch ev := event.(type) {
	case *gh.InstallationEvent:
		if err := h.dispatchInstallation(r, ev, deliveryID); err != nil {
			log.Printf("webhook: installation dispatch failed delivery=%s err=%v", deliveryID, err)
			httputil.WriteError(w, http.StatusInternalServerError, "dispatch failed")
			return
		}
	case *gh.InstallationRepositoriesEvent:
		// No persistence: repo membership is queried on demand. Logging the
		// metadata is enough to confirm the event arrived if we need to
		// debug later.
		log.Printf("webhook: installation_repositories action=%s delivery=%s (ignored — no cache)",
			ev.GetAction(), deliveryID)
	case *gh.PullRequestEvent:
		if err := h.dispatchPullRequest(r, ev, deliveryID); err != nil {
			log.Printf("webhook: pull_request dispatch failed delivery=%s err=%v", deliveryID, err)
			httputil.WriteError(w, http.StatusInternalServerError, "dispatch failed")
			return
		}
	case *gh.PullRequestReviewEvent:
		if err := h.dispatchPullRequestReview(r, ev, deliveryID); err != nil {
			log.Printf("webhook: pull_request_review dispatch failed delivery=%s err=%v", deliveryID, err)
			httputil.WriteError(w, http.StatusInternalServerError, "dispatch failed")
			return
		}
	case *gh.PullRequestReviewCommentEvent:
		if err := h.dispatchPullRequestReviewComment(r, ev, deliveryID); err != nil {
			log.Printf("webhook: pull_request_review_comment dispatch failed delivery=%s err=%v", deliveryID, err)
			httputil.WriteError(w, http.StatusInternalServerError, "dispatch failed")
			return
		}
	case *gh.IssueCommentEvent:
		if err := h.dispatchIssueComment(r, ev, deliveryID); err != nil {
			log.Printf("webhook: issue_comment dispatch failed delivery=%s err=%v", deliveryID, err)
			httputil.WriteError(w, http.StatusInternalServerError, "dispatch failed")
			return
		}
	case *gh.PushEvent:
		if err := h.dispatchPush(r, ev, deliveryID); err != nil {
			log.Printf("webhook: push dispatch failed delivery=%s err=%v", deliveryID, err)
			httputil.WriteError(w, http.StatusInternalServerError, "dispatch failed")
			return
		}
	default:
		log.Printf("webhook: ignored event=%s delivery=%s", eventType, deliveryID)
	}

	log.Printf("webhook: processed event=%s delivery=%s", eventType, deliveryID)
	httputil.WriteJSON(w, http.StatusOK, map[string]string{"status": "accepted"})
}

func (h *Handler) dispatchInstallation(r *http.Request, ev *gh.InstallationEvent, deliveryID string) error {
	if h.installationEvent == nil {
		return nil
	}
	inst := ev.GetInstallation()
	if inst == nil || inst.Account == nil {
		log.Printf("webhook: installation event missing installation/account delivery=%s", deliveryID)
		return nil
	}
	cmd := installationevent.Command{
		Action:       installationevent.Action(ev.GetAction()),
		Provider:     vcs.ProviderGitHub,
		ExternalID:   strconv.FormatInt(inst.GetID(), 10),
		AccountID:    inst.Account.GetID(),
		AccountLogin: inst.Account.GetLogin(),
		AccountType:  parseAccountType(inst.Account.GetType()),
		DeliveryID:   deliveryID,
	}
	_, err := h.installationEvent.Execute(r.Context(), cmd)
	return err
}

func (h *Handler) dispatchPullRequest(r *http.Request, ev *gh.PullRequestEvent, deliveryID string) error {
	if h.pullRequestEvent == nil {
		return nil
	}
	pr := ev.GetPullRequest()
	repo := ev.GetRepo()
	if pr == nil || repo == nil {
		log.Printf("webhook: pull_request missing pr/repo delivery=%s", deliveryID)
		return nil
	}
	cmd := pullrequestevent.Command{
		Action:         ev.GetAction(),
		Provider:       vcs.ProviderGitHub,
		InstallationID: installationIDFromEvent(ev.GetInstallation()),
		RepoFullName:   repo.GetFullName(),
		RepoID:         repo.GetID(),
		PRNumber:       pr.GetNumber(),
		PRTitle:        pr.GetTitle(),
		PRBody:         pr.GetBody(),
		HeadSHA:        pr.GetHead().GetSHA(),
		HeadBranch:     pr.GetHead().GetRef(),
		BaseBranch:     pr.GetBase().GetRef(),
		SenderLogin:    ev.GetSender().GetLogin(),
		DeliveryID:     deliveryID,
	}
	_, err := h.pullRequestEvent.Execute(r.Context(), cmd)
	return err
}

func (h *Handler) dispatchPullRequestReview(r *http.Request, ev *gh.PullRequestReviewEvent, deliveryID string) error {
	if h.pullRequestReviewEvent == nil {
		return nil
	}
	pr := ev.GetPullRequest()
	repo := ev.GetRepo()
	review := ev.GetReview()
	if pr == nil || repo == nil || review == nil {
		log.Printf("webhook: pull_request_review missing pr/repo/review delivery=%s", deliveryID)
		return nil
	}
	cmd := pullrequestreviewevent.Command{
		Action:         ev.GetAction(),
		Provider:       vcs.ProviderGitHub,
		InstallationID: installationIDFromEvent(ev.GetInstallation()),
		RepoFullName:   repo.GetFullName(),
		PRNumber:       pr.GetNumber(),
		ReviewState:    review.GetState(),
		ReviewBody:     review.GetBody(),
		ReviewerLogin:  review.GetUser().GetLogin(),
		SubmittedAt:    review.GetSubmittedAt().Time,
		DeliveryID:     deliveryID,
	}
	_, err := h.pullRequestReviewEvent.Execute(r.Context(), cmd)
	return err
}

func (h *Handler) dispatchPullRequestReviewComment(r *http.Request, ev *gh.PullRequestReviewCommentEvent, deliveryID string) error {
	if h.pullRequestReviewCommentEvent == nil {
		return nil
	}
	pr := ev.GetPullRequest()
	repo := ev.GetRepo()
	comment := ev.GetComment()
	if pr == nil || repo == nil || comment == nil {
		log.Printf("webhook: pull_request_review_comment missing pr/repo/comment delivery=%s", deliveryID)
		return nil
	}
	cmd := pullrequestreviewcommentevent.Command{
		Action:         ev.GetAction(),
		Provider:       vcs.ProviderGitHub,
		InstallationID: installationIDFromEvent(ev.GetInstallation()),
		RepoFullName:   repo.GetFullName(),
		PRNumber:       pr.GetNumber(),
		CommentID:      comment.GetID(),
		CommentBody:    comment.GetBody(),
		InReplyToID:    comment.GetInReplyTo(),
		CommenterLogin: comment.GetUser().GetLogin(),
		CreatedAt:      comment.GetCreatedAt().Time,
		DeliveryID:     deliveryID,
	}
	_, err := h.pullRequestReviewCommentEvent.Execute(r.Context(), cmd)
	return err
}

func (h *Handler) dispatchIssueComment(r *http.Request, ev *gh.IssueCommentEvent, deliveryID string) error {
	if h.issueCommentEvent == nil {
		return nil
	}
	issue := ev.GetIssue()
	repo := ev.GetRepo()
	comment := ev.GetComment()
	if issue == nil || repo == nil || comment == nil {
		log.Printf("webhook: issue_comment missing issue/repo/comment delivery=%s", deliveryID)
		return nil
	}
	cmd := issuecommentevent.Command{
		Action:         ev.GetAction(),
		Provider:       vcs.ProviderGitHub,
		InstallationID: installationIDFromEvent(ev.GetInstallation()),
		RepoFullName:   repo.GetFullName(),
		IssueNumber:    issue.GetNumber(),
		CommentID:      comment.GetID(),
		CommentBody:    comment.GetBody(),
		CommenterLogin: comment.GetUser().GetLogin(),
		CreatedAt:      comment.GetCreatedAt().Time,
		DeliveryID:     deliveryID,
	}
	_, err := h.issueCommentEvent.Execute(r.Context(), cmd)
	return err
}

func (h *Handler) dispatchPush(r *http.Request, ev *gh.PushEvent, deliveryID string) error {
	if h.pushEvent == nil {
		return nil
	}
	repo := ev.GetRepo()
	if repo == nil {
		log.Printf("webhook: push missing repo delivery=%s", deliveryID)
		return nil
	}
	cmd := pushevent.Command{
		Provider:       vcs.ProviderGitHub,
		InstallationID: installationIDFromEvent(ev.GetInstallation()),
		RepositoryRID:  repo.GetID(),
		RepoFullName:   repo.GetFullName(),
		Ref:            ev.GetRef(),
		HeadSHA:        ev.GetAfter(),
		PusherLogin:    ev.GetPusher().GetName(),
		Forced:         ev.GetForced(),
		DeliveryID:     deliveryID,
	}
	_, err := h.pushEvent.Execute(r.Context(), cmd)
	return err
}

func installationIDFromEvent(inst *gh.Installation) string {
	if inst == nil {
		return ""
	}
	return strconv.FormatInt(inst.GetID(), 10)
}

func parseAccountType(s string) vcs.AccountType {
	if s == "Organization" {
		return vcs.AccountTypeOrganization
	}
	return vcs.AccountTypeUser
}
