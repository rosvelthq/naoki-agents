package dependencies

import "naokiagents/service/core/ports/output"

type Repos struct {
	Account             output.AccountRepository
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
	NaokifileRevision   output.NaokifileRevisionRepository
	NaokifileHead       output.NaokifileHeadRepository
	NaokifileEvaluation output.NaokifileEvaluationRepository
	NaokifilePromotion  output.NaokifilePromotionRepository
	NaokifileThread     output.NaokifileThreadRepository
	Template            output.TemplateRepository
	SlackIntegration    output.SlackIntegrationRepository
}
