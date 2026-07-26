package dependencies

import (
	signin "naokiagents/service/core/application/usecases/identity/capabilities/authentication/signin"
	signup "naokiagents/service/core/application/usecases/identity/capabilities/authentication/signup"
	sendotp "naokiagents/service/core/application/usecases/identity/capabilities/otp/send"
	verifyotp "naokiagents/service/core/application/usecases/identity/capabilities/otp/verify"
	getavatar "naokiagents/service/core/application/usecases/identity/resources/avatars/get"
	removeavatar "naokiagents/service/core/application/usecases/identity/resources/avatars/remove"
	setavatar "naokiagents/service/core/application/usecases/identity/resources/avatars/set"
	createorganization "naokiagents/service/core/application/usecases/organizations/resources/organizations/create"
	listorganizations "naokiagents/service/core/application/usecases/organizations/resources/organizations/list"
	listorganizationroles "naokiagents/service/core/application/usecases/organizations/resources/roles/list"
	generatebacklog "naokiagents/service/core/application/usecases/projects/capabilities/backlog/generate"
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
	GenerateBacklog *generatebacklog.UseCase

	Signup              *signup.UseCase
	Signin              *signin.UseCase
	SendOTP             *sendotp.UseCase
	VerifyOTP           *verifyotp.UseCase
	ListMyOrganizations *listorganizations.UseCase

	// Account avatar use cases (nil when image storage is disabled).
	SetAvatar    *setavatar.UseCase
	GetAvatar    *getavatar.UseCase
	RemoveAvatar *removeavatar.UseCase

	CreateOrganization *createorganization.UseCase
	ListOrgRoles       *listorganizationroles.UseCase
	ListProjectRoles   *listprojectroles.UseCase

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

	VCSInstallationWebhook             *installationwebhook.UseCase
	VCSPullRequestWebhook              *mergerequestwebhook.UseCase
	VCSPullRequestReviewWebhook        *mergereviewwebhook.UseCase
	VCSPullRequestReviewCommentWebhook *mergecommentwebhook.UseCase
	VCSPushWebhook                     *pushwebhook.UseCase
}
