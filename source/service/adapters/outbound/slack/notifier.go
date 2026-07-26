// Package slack implements the Slack outbound notification channel. It posts a
// message to the organization's connected incoming webhook, resolved by the
// notifier composite into the audience and read back here from context — the
// exact mirror of the email channel.
package slack

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"naokiagents/service/core/domain/outbound"
	"naokiagents/service/core/ports/output"
)

var _ output.OutboundNotifier = (*Notifier)(nil)

// Notifier posts one message per Execute to the audience's Slack webhook.
type Notifier struct {
	http *http.Client
}

// New returns a Slack notifier. httpClient may be nil (falls back to a
// 10s-timeout client).
func New(httpClient *http.Client) *Notifier {
	c := httpClient
	if c == nil {
		c = &http.Client{Timeout: 10 * time.Second}
	}
	return &Notifier{http: c}
}

func (n *Notifier) Execute(ctx context.Context, _ outbound.Scope, template outbound.Template, payload outbound.Payload) error {
	aud, ok := outbound.AudienceFromContext(ctx)
	if !ok || strings.TrimSpace(aud.SlackWebhookURL) == "" {
		// Org has not connected Slack — nothing to deliver.
		return nil
	}

	text := slackMessage(template, payload)
	body, err := json.Marshal(map[string]string{"text": text})
	if err != nil {
		return fmt.Errorf("marshal slack payload: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, aud.SlackWebhookURL, bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("build slack request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := n.http.Do(req)
	if err != nil {
		return fmt.Errorf("post to slack webhook: %w", err)
	}
	defer resp.Body.Close()
	respBody, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<16))
	if resp.StatusCode >= 400 {
		// Slack incoming webhooks return a short plaintext reason (e.g.
		// "no_service", "channel_not_found"). Surface it for the audit trail
		// without leaking the webhook URL.
		return fmt.Errorf("slack webhook: http %d: %s", resp.StatusCode, strings.TrimSpace(string(respBody)))
	}
	return nil
}

func slackMessage(template outbound.Template, payload outbound.Payload) string {
	link := payload["url"]
	reason := payload["reason"]
	if strings.TrimSpace(reason) == "" {
		reason = "—"
	}
	switch template {
	case outbound.TemplateReviewRequested:
		return fmt.Sprintf(":eyes: *Review requested*\nA ticket is ready for review.\n<%s>\n_Reason:_ %s", link, reason)
	case outbound.TemplateClarificationNeeded:
		return fmt.Sprintf(":question: *Clarification needed*\nA ticket is blocked waiting for clarification.\n<%s>\n_Reason:_ %s", link, reason)
	case outbound.TemplateBlockedExternal:
		return fmt.Sprintf(":no_entry: *Ticket blocked*\nA ticket is blocked on an external dependency.\n<%s>\n_Reason:_ %s", link, reason)
	case outbound.TemplateInvestigationDone:
		return fmt.Sprintf(":white_check_mark: *Investigation complete*\n<%s>\n_Reason:_ %s", link, reason)
	default:
		return fmt.Sprintf("*Naoki: %s*\nState: %s/%s/%s\n<%s>",
			template, payload["status"], payload["substatus"], payload["agentic"], link)
	}
}
