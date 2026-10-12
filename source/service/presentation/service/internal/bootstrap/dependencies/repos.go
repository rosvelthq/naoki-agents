package dependencies

import "naokiagents/service/core/ports/output"

type Repos struct {
	Account             output.AccountRepository
	AccountAvatar       output.AccountAvatarPointer
	Organization        output.OrganizationRepository
	OrgRole             output.OrgRoleRepository
	OrgSubStatus        output.OrgSubStatusRepository
	ProjectRole         output.ProjectRoleRepository
	VCSInstallation     output.VCSInstallationRepository
	VCSUserIdentity     output.VCSUserIdentityRepository
	VCSRepository       output.VCSRepositoryRepository
	VCSLinkLookup       output.VCSRepositoryLinkLookup
	RepoImageBuild      output.RepoImageBuildRepository
	Naokifile           output.NaokifileRepository
	Template            output.TemplateRepository
	SlackIntegration    output.SlackIntegrationRepository
	SupabaseIntegration output.SupabaseIntegrationRepository

	BillingPlan         output.BillingPlanRepository
	BillingSubscription output.BillingSubscriptionRepository
	BillingOverride     output.BillingEntitlementOverrideRepository
	BillingEvent        output.BillingWebhookEventRepository
	LLMOrgCredential    output.LLMOrgCredentialRepository
	LLMOrgModel         output.LLMOrgModelRepository
	OrgRuntimeSettings  output.OrgRuntimeSettingsRepository
	LLMSpendLimit       output.LLMSpendLimitRepository
	Thread              output.ThreadRepository
}
