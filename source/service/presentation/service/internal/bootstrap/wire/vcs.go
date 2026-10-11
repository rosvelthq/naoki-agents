package wire

import (
	"context"
	"fmt"
	"os"
	"strings"

	statesigner "naokiagents/service/adapters/installstatesigner/hmac"
	ghvcs "naokiagents/service/adapters/vcsprovider/github"
	"naokiagents/service/core/application/library/pushdispatch"
	vcsusertokensvc "naokiagents/service/core/application/services/vcsusertoken"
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
	"naokiagents/service/core/domain/vcs"
	"naokiagents/service/core/ports/output"
	"naokiagents/service/infrastructure/di"
	"naokiagents/service/presentation/service/internal/bootstrap/composition"
	"naokiagents/service/presentation/service/internal/bootstrap/config"
	"naokiagents/service/presentation/service/internal/bootstrap/dependencies"
)

func WireVCS(cfg config.Config, d *dependencies.Dependencies, s *state) error {
	r := &d.Repos
	vcsReg := d.Infra.VCSRegistry

	d.Infra.VCSWebhookSecret = cfg.GitHub.App.WebhookSecret
	if cfg.GitHub.App.WebhookSecret != "" {
		pushQ, inbox := pushdispatch.NewGitHubPushQueue(cfg.GitHub.PushQueueSize)
		d.Infra.GitHubPushInbox = inbox
		d.Infra.DispatchGitHubPush = pushQ.Dispatch

		d.UseCases.VCSInstallationWebhook = installationwebhook.NewUseCase(r.VCSInstallation)
		d.UseCases.VCSPullRequestWebhook = mergerequestwebhook.NewUseCase()
		d.UseCases.VCSPullRequestReviewWebhook = mergereviewwebhook.NewUseCase()
		d.UseCases.VCSPullRequestReviewCommentWebhook = mergecommentwebhook.NewUseCase()
		d.UseCases.VCSPushWebhook = pushwebhook.NewUseCase(pushQ, r.VCSInstallation, r.VCSRepository, r.VCSLinkLookup, d.Services.JobDispatch)
	}

	var userOAuthClient output.VCSUserOAuthClient

	if s.vcsAppClient != nil && cfg.GitHub.App.Slug != "" {
		secret := strings.TrimSpace(cfg.GitHub.App.InstallStateSecret)
		if secret == "" {
			return fmt.Errorf("GITHUB_INSTALL_STATE_SECRET is required when GITHUB_APP_SLUG is set")
		}
		signer, err := statesigner.New([]byte(secret))
		if err != nil {
			return fmt.Errorf("init install state signer: %w", err)
		}
		d.UseCases.StartVCSInstall = startinstall.NewUseCase(startinstall.Config{AppSlug: cfg.GitHub.App.Slug}, signer)
		d.UseCases.CompleteVCSInstall = completeinstall.NewUseCase(signer, s.vcsAppClient, r.VCSInstallation)
		d.Infra.VCSInstallSuccessRedirectURL = cfg.GitHub.App.InstallSuccessRedirectURL
	}

	oauthClientID := strings.TrimSpace(cfg.GitHub.OAuth.ClientID)
	oauthClientSecret := strings.TrimSpace(cfg.GitHub.OAuth.ClientSecret)
	oauthRedirect := strings.TrimSpace(cfg.GitHub.OAuth.RedirectURL)
	oauthStateSecret := strings.TrimSpace(cfg.GitHub.OAuth.StateSecret)
	if oauthClientID != "" || oauthClientSecret != "" || oauthRedirect != "" || oauthStateSecret != "" {
		if oauthClientID == "" || oauthClientSecret == "" || oauthRedirect == "" || oauthStateSecret == "" {
			return fmt.Errorf("GitHub user OAuth requires GITHUB_OAUTH_CLIENT_ID, GITHUB_OAUTH_CLIENT_SECRET, GITHUB_OAUTH_REDIRECT_URL, and GITHUB_OAUTH_STATE_SECRET")
		}
		oauthSigner, err := statesigner.NewOAuth([]byte(oauthStateSecret))
		if err != nil {
			return fmt.Errorf("init oauth state signer: %w", err)
		}
		userClient, err := ghvcs.NewUserOAuthClient(ghvcs.UserOAuthConfig{
			ClientID: oauthClientID, ClientSecret: oauthClientSecret,
			RedirectURL: oauthRedirect, Scope: cfg.GitHub.OAuth.Scope,
		}, nil)
		if err != nil {
			return fmt.Errorf("init github user oauth client: %w", err)
		}
		userOAuthClient = userClient
		d.UseCases.StartVCSOAuth = startoauth.NewUseCase(userClient, oauthSigner)
		d.UseCases.CompleteVCSOAuth = completeoauth.NewUseCase(oauthSigner, userClient, r.VCSUserIdentity)
		userTokens := vcsusertokensvc.NewService(r.VCSUserIdentity, userClient)
		d.UseCases.ListVCSInstallations = listinsts.NewUseCase(userTokens, userClient)
		d.UseCases.ListVCSInstallationRepos = listinstrepos.NewUseCase(userTokens, userClient)
		d.Infra.VCSOAuthRedirectURL = oauthRedirect
	}

	if vcsReg != nil {
		// Expose the GitHub OAuth start use case to the scoped graph so the chat
		// connect-GitHub write tool can resolve it per request. Registered here
		// (not in the OAuth block) because the scoped container (d.App) is only
		// guaranteed wired alongside the hosted VCS registry.
		if d.UseCases.StartVCSOAuth != nil {
			composition.AddSingleton(d.App, func(di.Resolver) (*startoauth.UseCase, error) {
				return d.UseCases.StartVCSOAuth, nil
			})
		}
		hostedProv, _ := vcs.ParseProviderKind(cfg.HostedVCS.Provider)
		composition.RegisterVCSOrgUseCases(d.App, composition.VCSOrgRegisterDeps{
			RegisterDeps: composition.RegisterDeps{
				TxMgr:          s.txMgr,
				JobDispatch:    d.Services.JobDispatch,
				Broadcast:      d.Services.Broadcast,
				PricingCatalog: d.Infra.LLMPricing,
				Platform: composition.PlatformRepos{
					Naokifile:       r.Naokifile,
					VCSInstallation: r.VCSInstallation,
					VCSRepository:   r.VCSRepository,
					// Repository setups read the latest image build to tell
					// building from verifying.
					RepoImageBuild: r.RepoImageBuild,
					Template:       r.Template,
					JobQueue:       s.jobQueueAll,
				},
			},
			VCSUserIdentity:       r.VCSUserIdentity,
			VCSInstallation:       r.VCSInstallation,
			VCSRepository:         r.VCSRepository,
			Template:              r.Template,
			UserOAuthClient:       userOAuthClient,
			HostedVCSProvider:     hostedProv,
			HostedVCSInstallation: cfg.HostedVCS.Installation,
		})

		if cfg.HostedVCS.Provider != "" && cfg.HostedVCS.Installation != "" {
			prov, err := vcs.ParseProviderKind(cfg.HostedVCS.Provider)
			if err != nil {
				fmt.Fprintf(os.Stderr, "bootstrap: invalid HOSTED_VCS_PROVIDER %q: %v\n", cfg.HostedVCS.Provider, err)
			} else {
				resolved, err := resolveHostedInstallation(
					context.Background(), s.vcsAppClient, r.VCSInstallation, prov, cfg.HostedVCS.Installation,
				)
				if err != nil {
					fmt.Fprintf(os.Stderr, "bootstrap: hosted installation unavailable: %v\n", err)
				} else {
					fmt.Fprintf(os.Stderr, "bootstrap: hosted installation ready provider=%s account=%s id=%s\n",
						resolved.Provider, resolved.AccountLogin, resolved.ID)
				}
			}
		}
	}

	return nil
}

// missingJobPrereqs says why the evaluation worker cannot run. It asks about the
// Ecosystems service rather than the driver under it — that is what the worker
// uses — and keeps naming the environment variable, because the person reading
// this line on stderr has to know what to set.
func missingJobPrereqs(ecosystems dependencies.EcosystemService, reg output.VCSProviderRegistry) []string {
	var missing []string
	if ecosystems == nil {
		missing = append(missing, "INTERNAL__POD__DRIVER is not set")
	}
	if reg == nil {
		missing = append(missing, "GitHub App credentials are not configured")
	}
	return missing
}

func resolveHostedInstallation(
	ctx context.Context,
	appClient output.VCSAppClient,
	installations output.VCSInstallationRepository,
	provider vcs.ProviderKind,
	installationRID string,
) (*vcs.Installation, error) {
	inst, err := installations.GetByInstallationRID(ctx, provider, installationRID)
	if err != nil {
		return nil, fmt.Errorf("lookup hosted installation: %w", err)
	}
	if inst != nil {
		return inst, nil
	}
	ghInst, err := appClient.GetInstallation(ctx, installationRID)
	if err != nil {
		return nil, fmt.Errorf("fetch installation from provider: %w", err)
	}
	ghInst.Provider = provider
	if ghInst.Status == "" {
		ghInst.Status = vcs.InstallationStatusActive
	}
	if _, err := installations.Upsert(ctx, *ghInst); err != nil {
		return nil, fmt.Errorf("upsert hosted installation: %w", err)
	}
	inst, err = installations.GetByInstallationRID(ctx, provider, installationRID)
	if err != nil {
		return nil, fmt.Errorf("re-read hosted installation: %w", err)
	}
	if inst == nil {
		return nil, fmt.Errorf("hosted installation %s disappeared after upsert", installationRID)
	}
	return inst, nil
}
