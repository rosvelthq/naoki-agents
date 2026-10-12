package dependencies

import (
	checkoutwebhook "naokiagents/service/core/application/usecases/billing/capabilities/webhooks/checkout"
	subscriptionwebhook "naokiagents/service/core/application/usecases/billing/capabilities/webhooks/subscription"
	listplans "naokiagents/service/core/application/usecases/billing/resources/plans/list"
	signin "naokiagents/service/core/application/usecases/identity/capabilities/authentication/signin"
	signup "naokiagents/service/core/application/usecases/identity/capabilities/authentication/signup"
	sendotp "naokiagents/service/core/application/usecases/identity/capabilities/otp/send"
	verifyotp "naokiagents/service/core/application/usecases/identity/capabilities/otp/verify"
	getavatar "naokiagents/service/core/application/usecases/identity/resources/avatars/get"
	removeavatar "naokiagents/service/core/application/usecases/identity/resources/avatars/remove"
	setavatar "naokiagents/service/core/application/usecases/identity/resources/avatars/set"
	recalculateusage "naokiagents/service/core/application/usecases/orchestrator/capabilities/llmusage/recalculate"
	completesupabase "naokiagents/service/core/application/usecases/organizations/capabilities/supabaseconnections/complete"
	startsupabase "naokiagents/service/core/application/usecases/organizations/capabilities/supabaseconnections/start"
	createllmcredential "naokiagents/service/core/application/usecases/organizations/resources/llmcredentials/create"
	deletellmcredential "naokiagents/service/core/application/usecases/organizations/resources/llmcredentials/delete"
	listllmcredentials "naokiagents/service/core/application/usecases/organizations/resources/llmcredentials/list"
	verifyllmcredential "naokiagents/service/core/application/usecases/organizations/resources/llmcredentials/verify"
	listllmmodels "naokiagents/service/core/application/usecases/organizations/resources/llmmodels/list"
	resetllmmodels "naokiagents/service/core/application/usecases/organizations/resources/llmmodels/reset"
	updatellmmodels "naokiagents/service/core/application/usecases/organizations/resources/llmmodels/update"
	getllmspendlimits "naokiagents/service/core/application/usecases/organizations/resources/llmspendlimits/get"
	updatellmspendlimits "naokiagents/service/core/application/usecases/organizations/resources/llmspendlimits/update"
	createorganization "naokiagents/service/core/application/usecases/organizations/resources/organizations/create"
	listorganizations "naokiagents/service/core/application/usecases/organizations/resources/organizations/list"
	listorganizationroles "naokiagents/service/core/application/usecases/organizations/resources/roles/list"
	getruntimesettings "naokiagents/service/core/application/usecases/organizations/resources/runtimesettings/get"
	updateruntimesettings "naokiagents/service/core/application/usecases/organizations/resources/runtimesettings/update"
	disconnectsupabase "naokiagents/service/core/application/usecases/organizations/resources/supabaseconnections/disconnect"
	listsupabaseconnections "naokiagents/service/core/application/usecases/organizations/resources/supabaseconnections/list"
	generatebacklog "naokiagents/service/core/application/usecases/projects/capabilities/backlog/generate"
	discoversupabase "naokiagents/service/core/application/usecases/projects/capabilities/supabaseprojects/discover"
	linkintegration "naokiagents/service/core/application/usecases/projects/resources/integrationresources/link"
	listintegrations "naokiagents/service/core/application/usecases/projects/resources/integrationresources/list"
	listintegrationrefs "naokiagents/service/core/application/usecases/projects/resources/integrationresources/listreferences"
	renameintegration "naokiagents/service/core/application/usecases/projects/resources/integrationresources/rename"
	unlinkintegration "naokiagents/service/core/application/usecases/projects/resources/integrationresources/unlink"
	listprojectroles "naokiagents/service/core/application/usecases/projects/resources/roles/list"
	slackdisconnect "naokiagents/service/core/application/usecases/slack/disconnect"
	completeslack "naokiagents/service/core/application/usecases/slack/oauth/complete"
	startslack "naokiagents/service/core/application/usecases/slack/oauth/start"
	slackstatus "naokiagents/service/core/application/usecases/slack/status"
	completeinstall "naokiagents/service/core/application/usecases/vcs/capabilities/installations/complete"
	startinstall "naokiagents/service/core/application/usecases/vcs/capabilities/installations/start"
	completeoauth "naokiagents/service/core/application/usecases/vcs/capabilities/oauth/complete"
	startoauth "naokiagents/service/core/application/usecases/vcs/capabilities/oauth/start"
	installationwebhook "naokiagents/service/core/application/usecases/vcs/capabilities/webhooks/installation"
	mergecommentwebhook "naokiagents/service/core/application/usecases/vcs/capabilities/webhooks/mergecomment"
	mergerequestwebhook "naokiagents/service/core/application/usecases/vcs/capabilities/webhooks/mergerequest"
	mergereviewwebhook "naokiagents/service/core/application/usecases/vcs/capabilities/webhooks/mergereview"
	pushwebhook "naokiagents/service/core/application/usecases/vcs/capabilities/webhooks/push"
	listinsts "naokiagents/service/core/application/usecases/vcs/resources/installations/list"
	listinstrepos "naokiagents/service/core/application/usecases/vcs/resources/repositories/listforinstallation"
)

// UseCaseDeps holds globally wired use cases. Org-scoped use cases resolve from d.App per request/job.
type UseCaseDeps struct {
	RecalculateLLMUsage *recalculateusage.UseCase
	GenerateBacklog     *generatebacklog.UseCase

	Signup              *signup.UseCase
	Signin              *signin.UseCase
	SendOTP             *sendotp.UseCase
	VerifyOTP           *verifyotp.UseCase
	ListMyOrganizations *listorganizations.UseCase

	// Account avatar use cases (nil when image storage is disabled).
	SetAvatar    *setavatar.UseCase
	GetAvatar    *getavatar.UseCase
	RemoveAvatar *removeavatar.UseCase

	CreateOrganization    *createorganization.UseCase
	CreateLLMCredential   *createllmcredential.UseCase
	ListLLMCredentials    *listllmcredentials.UseCase
	DeleteLLMCredential   *deletellmcredential.UseCase
	VerifyLLMCredential   *verifyllmcredential.UseCase
	ListLLMModels         *listllmmodels.UseCase
	UpdateLLMModels       *updatellmmodels.UseCase
	ResetLLMModels        *resetllmmodels.UseCase
	GetRuntimeSettings    *getruntimesettings.UseCase
	UpdateRuntimeSettings *updateruntimesettings.UseCase
	ListOrgRoles          *listorganizationroles.UseCase
	ListProjectRoles      *listprojectroles.UseCase
	ListBillingPlans      *listplans.UseCase
	CheckoutWebhook       *checkoutwebhook.UseCase
	SubscriptionWebhook   *subscriptionwebhook.UseCase
	GetLLMSpendLimits     *getllmspendlimits.UseCase
	UpdateLLMSpendLimits  *updatellmspendlimits.UseCase

	StartVCSInstall          *startinstall.UseCase
	CompleteVCSInstall       *completeinstall.UseCase
	StartVCSOAuth            *startoauth.UseCase
	CompleteVCSOAuth         *completeoauth.UseCase
	ListVCSInstallations     *listinsts.UseCase
	ListVCSInstallationRepos *listinstrepos.UseCase

	StartSlackOAuth    *startslack.UseCase
	CompleteSlackOAuth *completeslack.UseCase
	SlackStatus        *slackstatus.UseCase
	SlackDisconnect    *slackdisconnect.UseCase

	StartSupabaseOAuth        *startsupabase.UseCase
	CompleteSupabaseOAuth     *completesupabase.UseCase
	ListSupabaseConnections   *listsupabaseconnections.UseCase
	DisconnectSupabase        *disconnectsupabase.UseCase
	DiscoverSupabaseProjects  *discoversupabase.UseCase
	LinkSupabaseProject       *linkintegration.UseCase
	ListProjectIntegrations   *listintegrations.UseCase
	ListIntegrationReferences *listintegrationrefs.UseCase
	RenameIntegrationResource *renameintegration.UseCase
	UnlinkSupabaseProject     *unlinkintegration.UseCase

	VCSInstallationWebhook             *installationwebhook.UseCase
	VCSPullRequestWebhook              *mergerequestwebhook.UseCase
	VCSPullRequestReviewWebhook        *mergereviewwebhook.UseCase
	VCSPullRequestReviewCommentWebhook *mergecommentwebhook.UseCase
	VCSPushWebhook                     *pushwebhook.UseCase
}
