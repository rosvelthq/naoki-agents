package dependencies

import "naokiagents/service/core/ports/output"

type Repos struct {
	Account            output.AccountRepository
	Organization       output.OrganizationRepository
	OrgRole            output.OrgRoleRepository
	OrgSubStatus       output.OrgSubStatusRepository
	OrgAgent           output.OrgAgentRepository
	OrgSkill           output.OrgSkillRepository
	OrgDirective       output.OrgDirectiveRepository
	TicketAgent        output.TicketAgentRepository
	ProjectMember      output.ProjectMemberRepository
	ProjectRole        output.ProjectRoleRepository
	InviteToken        output.InviteTokenRepository
	Project            output.ProjectRepository
	TicketTracker      output.TicketTrackerRepository
	Ticket             output.TicketRepository
	VCSInstallation    output.VCSInstallationRepository
	VCSUserIdentity    output.VCSUserIdentityRepository
	VCSRepository      output.VCSRepositoryRepository
	VCSRepoLink        output.VCSRepositoryLinkRepository
	RepoImageBuild     output.RepoImageBuildRepository
	Naokifile          output.NaokifileRepository
	TicketEvent        output.TicketEventRepository
	ProjectEnv         output.ProjectEnvRepository
	Template           output.TemplateRepository
	ProjectSecretVault output.ProjectSecretVault
	Chat               output.ChatRepository
}
