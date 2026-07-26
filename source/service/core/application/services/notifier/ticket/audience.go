package ticket

import (
	"context"
	"fmt"

	"naokiagents/service/core/domain/outbound"
	"naokiagents/service/core/ports/output"
)

// AudienceConfig tunes ticket audience resolution.
type AudienceConfig struct {
	MaxRecipients int
	FallbackEmail string
}

// AudienceResolver resolves emails for ScopeTicket via tickets:read, plus the
// organization's Slack webhook when Slack is connected.
type AudienceResolver struct {
	tickets        output.TicketRepository
	trackers       output.TicketTrackerRepository
	projectMembers output.ProjectMemberRepository
	permissions    output.PermissionEnforcer
	accounts       output.AccountRepository
	slack          output.SlackIntegrationRepository
	cfg            AudienceConfig
}

func NewAudienceResolver(
	tickets output.TicketRepository,
	trackers output.TicketTrackerRepository,
	projectMembers output.ProjectMemberRepository,
	permissions output.PermissionEnforcer,
	accounts output.AccountRepository,
	cfg AudienceConfig,
) *AudienceResolver {
	return &AudienceResolver{
		tickets:        tickets,
		trackers:       trackers,
		projectMembers: projectMembers,
		permissions:    permissions,
		accounts:       accounts,
		cfg:            cfg,
	}
}

// WithSlack attaches the Slack integration repository so resolution also emits
// the organization's connected webhook. Optional: when unset (or the org has no
// connection), the Slack channel simply no-ops. Returns the resolver for
// chaining at the composition site.
func (r *AudienceResolver) WithSlack(repo output.SlackIntegrationRepository) *AudienceResolver {
	r.slack = repo
	return r
}

func (r *AudienceResolver) Resolve(ctx context.Context, scope outbound.Scope) (outbound.Audience, error) {
	if scope.Kind != outbound.ScopeTicket {
		return outbound.Audience{}, fmt.Errorf("ticket audience: unsupported scope kind %q", scope.Kind)
	}
	out := outbound.Audience{}

	t, err := r.tickets.GetByID(ctx, scope.Value)
	if err != nil {
		return out, fmt.Errorf("ticket audience: get ticket: %w", err)
	}
	if t == nil {
		return r.applyFallback(out), nil
	}

	// Slack is org-scoped: resolve the connected webhook (if any) from the
	// ticket's organization. Failures here are non-fatal — email delivery must
	// not depend on Slack lookups.
	if r.slack != nil && t.OrganizationID != "" {
		if integration, err := r.slack.GetByOrganization(ctx, t.OrganizationID); err == nil && integration.Connected() {
			out.SlackWebhookURL = integration.WebhookURL
		}
	}

	tracker, err := r.trackers.GetByID(ctx, t.TicketTrackerID)
	if err != nil {
		return out, fmt.Errorf("ticket audience: get tracker: %w", err)
	}
	if tracker == nil {
		return r.applyFallback(out), nil
	}

	members, err := r.projectMembers.List(ctx, tracker.ProjectID)
	if err != nil {
		return out, fmt.Errorf("ticket audience: list members: %w", err)
	}

	allowed := make([]string, 0, len(members))
	for _, m := range members {
		if r.permissions != nil {
			if err := r.permissions.CanInProject(ctx, m.AccountID, tracker.ProjectID, "tickets", "read"); err != nil {
				continue
			}
		}
		allowed = append(allowed, m.AccountID)
	}

	if len(allowed) > 0 && r.accounts != nil {
		emails, err := r.accounts.GetEmailsByAccountIDs(ctx, allowed)
		if err != nil {
			return out, fmt.Errorf("ticket audience: emails: %w", err)
		}
		seen := make(map[string]struct{})
		for _, id := range allowed {
			if e, ok := emails[id]; ok && e != "" {
				if _, dup := seen[e]; dup {
					continue
				}
				seen[e] = struct{}{}
				out.Emails = append(out.Emails, e)
				if r.cfg.MaxRecipients > 0 && len(out.Emails) >= r.cfg.MaxRecipients {
					break
				}
			}
		}
	}

	return r.applyFallback(out), nil
}

func (r *AudienceResolver) applyFallback(in outbound.Audience) outbound.Audience {
	if len(in.Emails) == 0 && r.cfg.FallbackEmail != "" {
		in.Emails = append(in.Emails, r.cfg.FallbackEmail)
	}
	return in
}
