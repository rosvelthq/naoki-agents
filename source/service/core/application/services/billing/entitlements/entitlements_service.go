package entitlements

import (
	"context"
	"fmt"

	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/domain/billing"
	"naokiagents/service/core/ports/output"
)

type Service struct {
	enabled         bool
	defaultPlanCode string
	plans           output.BillingPlanRepository
	subs            output.BillingSubscriptionRepository
	overrides       output.BillingEntitlementOverrideRepository
	orgs            output.OrganizationRepository
	projects        output.ProjectRepository
	links           output.VCSRepositoryLinkRepository
	tickets         output.TicketRepository
	threads         output.ThreadRepository
	mcp             output.MCPServerRepository
	credentials     output.LLMOrgCredentialRepository
	previewUsage    output.EnvironmentUsageRepository
}

type disabledService struct{}

var _ interfaces.EntitlementsService = (*Service)(nil)
var _ interfaces.EntitlementsService = (*disabledService)(nil)

func NewService(
	enabled bool,
	defaultPlanCode string,
	plans output.BillingPlanRepository,
	subs output.BillingSubscriptionRepository,
	overrides output.BillingEntitlementOverrideRepository,
	orgs output.OrganizationRepository,
	projects output.ProjectRepository,
	links output.VCSRepositoryLinkRepository,
	tickets output.TicketRepository,
	threads output.ThreadRepository,
	mcp output.MCPServerRepository,
	credentials output.LLMOrgCredentialRepository,
	previewUsage output.EnvironmentUsageRepository,
) interfaces.EntitlementsService {
	if !enabled {
		return &disabledService{}
	}
	if defaultPlanCode == "" {
		panic("entitlements: default plan code is required")
	}
	if plans == nil {
		panic("entitlements: plan repository is required")
	}
	if subs == nil {
		panic("entitlements: subscription repository is required")
	}
	if overrides == nil {
		panic("entitlements: override repository is required")
	}
	if orgs == nil {
		panic("entitlements: organization repository is required")
	}
	if projects == nil {
		panic("entitlements: project repository is required")
	}
	if links == nil {
		panic("entitlements: repository link repository is required")
	}
	if tickets == nil {
		panic("entitlements: ticket repository is required")
	}
	if threads == nil {
		panic("entitlements: thread repository is required")
	}
	if mcp == nil {
		panic("entitlements: mcp server repository is required")
	}
	if credentials == nil {
		panic("entitlements: LLM credential repository is required")
	}
	if previewUsage == nil {
		panic("entitlements: environment usage repository is required")
	}
	return &Service{
		enabled:         true,
		defaultPlanCode: defaultPlanCode,
		plans:           plans,
		subs:            subs,
		overrides:       overrides,
		orgs:            orgs,
		projects:        projects,
		links:           links,
		tickets:         tickets,
		threads:         threads,
		mcp:             mcp,
		credentials:     credentials,
		previewUsage:    previewUsage,
	}
}

func (s *disabledService) Snapshot(context.Context, string) (interfaces.EntitlementsSnapshot, error) {
	unlimited := billing.Unlimited()
	values := make(map[billing.Feature]interfaces.EntitlementValue, len(billing.AllFeatures()))
	for _, f := range billing.AllFeatures() {
		values[f] = interfaces.EntitlementValue{Limit: unlimited}
	}
	return interfaces.EntitlementsSnapshot{
		Package: billing.Package{
			Code:        billing.DefaultPlanCode,
			Interval:    billing.IntervalMonth,
			BillingMode: billing.BillingModeFlat,
			Name:        "Disabled",
			Limits: billing.Limits{
				Seats: unlimited, Projects: unlimited, Repositories: unlimited,
				Tickets: unlimited, ThreadsPerTicket: unlimited, MCPServers: unlimited, CustomLLMKeys: unlimited,
				PreviewConcurrentVCPU: unlimited, PreviewConcurrentMemoryMiB: unlimited, PreviewVCPUHoursMonth: unlimited,
			},
			Active: true,
		},
		Subscription: billing.Subscription{Status: billing.SubscriptionActive, Seats: 1},
		Values:       values,
	}, nil
}

func (s *disabledService) Check(context.Context, interfaces.EntitlementCheck) error {
	return nil
}

func (s *disabledService) CheckWithinQuota(context.Context, string) error {
	return nil
}

func (s *Service) resolveEffective(ctx context.Context, organizationID string) (billing.Subscription, billing.Package, error) {
	free, err := s.plans.GetByCodeAndInterval(ctx, s.defaultPlanCode, billing.IntervalMonth)
	if err != nil {
		return billing.Subscription{}, billing.Package{}, fmt.Errorf("load default plan: %w", err)
	}
	if free == nil {
		return billing.Subscription{}, billing.Package{}, billing.ErrPlanNotFound
	}
	sub, err := s.subs.GetByOrganization(ctx, organizationID)
	if err != nil {
		return billing.Subscription{}, billing.Package{}, fmt.Errorf("get subscription: %w", err)
	}
	if sub == nil {
		ensured, err := s.subs.EnsureFree(ctx, organizationID, free.ID)
		if err != nil {
			return billing.Subscription{}, billing.Package{}, fmt.Errorf("ensure free subscription: %w", err)
		}
		sub = &ensured
	}
	return *sub, sub.EffectivePackage(*free), nil
}

func (s *Service) count(ctx context.Context, organizationID string, feature billing.Feature, subjectID string) (int64, error) {
	switch feature {
	case billing.FeatureSeats:
		return s.orgs.CountActiveMembers(ctx, organizationID)
	case billing.FeatureProjects:
		return s.projects.CountByOrganization(ctx, organizationID)
	case billing.FeatureRepositories:
		return s.links.CountByOrganization(ctx, organizationID)
	case billing.FeatureTickets:
		return s.tickets.CountByOrganization(ctx, organizationID)
	case billing.FeatureThreadsPerTicket:
		return s.threads.CountNonSystemByTicket(ctx, organizationID, subjectID)
	case billing.FeatureMCPServers:
		return s.mcp.CountByOrganization(ctx, organizationID)
	case billing.FeatureCustomLLMKeys:
		return s.credentials.CountByOrganization(ctx, organizationID)
	default:
		return 0, fmt.Errorf("%w: unknown feature %q", billing.ErrInvalidEntitlement, feature)
	}
}
