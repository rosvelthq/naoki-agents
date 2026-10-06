package integrations

// StartGitHubInstallResponse returns the URL the browser must redirect to.
// The frontend is responsible for performing the redirect.
type StartGitHubInstallResponse struct {
	RedirectURL string `json:"redirect_url"`
}

// StartGitHubUserOAuthRequest carries the organization context from which the
// user initiated the OAuth connect — required because the ensuing link
// action is always scoped to a single organization.
type StartGitHubUserOAuthRequest struct {
	OrganizationID string `json:"organization_id"`
}

type StartGitHubUserOAuthResponse struct {
	RedirectURL string `json:"redirect_url"`
}

// CompleteGitHubUserOAuthRequest is POSTed by the workbench callback page
// after GitHub redirects the browser back to it. The bearer token proves the
// caller is the same Naoki user; the signed state proves the code belongs to
// the flow that user started — both must agree or the exchange is rejected.
type CompleteGitHubUserOAuthRequest struct {
	Code  string `json:"code"`
	State string `json:"state"`
}

type CompleteGitHubUserOAuthResponse struct {
	Status         string `json:"status"`
	Login          string `json:"login"`
	OrganizationID string `json:"organization_id"`
}

// UserInstallationDTO is the public projection of an installation as seen
// via the OAuth-user listing. External id is returned as a string because
// the provider uses large integers; JSON consumers never need to do math.
type UserInstallationDTO struct {
	ExternalID   string `json:"external_id"`
	AccountID    int64  `json:"account_id"`
	AccountLogin string `json:"account_login"`
	AccountType  string `json:"account_type"`
	Status       string `json:"status"`
}

type ListUserInstallationsResponse struct {
	Installations []UserInstallationDTO `json:"installations"`
}

type InstallationRepoDTO struct {
	RepoID   int64  `json:"repo_id"`
	FullName string `json:"full_name"`
	Private  bool   `json:"private"`
	Admin    bool   `json:"admin"`
}

type ListInstallationRepositoriesResponse struct {
	Repositories []InstallationRepoDTO `json:"repositories"`
}

// LinkRepositoryRequest is the body of POST
// /v1/projects/{projectId}/repository-links. The server does not accept an
// installation row id here — only the provider-native id — so the client
// cannot reference an installation it should not know about.
type LinkRepositoryRequest struct {
	ExternalInstallationID string `json:"external_installation_id"`
	RepoID                 int64  `json:"repo_id"`
	RequireAdmin           bool   `json:"require_admin,omitempty"`
}

type LinkRepositoryResponse struct {
	LinkID         string `json:"link_id"`
	ProjectID      string `json:"project_id"`
	OrganizationID string `json:"organization_id"`
	InstallationID string `json:"installation_id"`
	RepoID         int64  `json:"repo_id"`
	RepoFullName   string `json:"repo_full_name"`
}

type RepositoryLinkDTO struct {
	ID                   string  `json:"id"`
	OrganizationID       string  `json:"organization_id"`
	ProjectID            string  `json:"project_id"`
	InstallationID       string  `json:"installation_id"`
	Provider             string  `json:"provider"`
	RepositoryID         string  `json:"repository_id"`
	RepoID               int64   `json:"repo_id"`
	RepoFullName         string  `json:"repo_full_name"`
	DefaultBranch        string  `json:"default_branch"`
	CreatedByUserID      string  `json:"created_by_user_id"`
	CreatedAt            string  `json:"created_at"`
	NaokifileStatus      string  `json:"naokifile_status"`
	NaokifileError       *string `json:"naokifile_error,omitempty"`
	NaokifileEvaluatedAt *string `json:"naokifile_evaluated_at,omitempty"`
}

type ListRepositoryLinksResponse struct {
	Links []RepositoryLinkDTO `json:"links"`
}

type ListRepositoryLinkBranchesResponse struct {
	Branches []string `json:"branches"`
}

type UpdateRepositoryLinkBranchRequest struct {
	Branch string `json:"branch"`
}

// EvaluateRepositoryLinkResponse reports whether a new NAOKIFILE evaluation
// was queued ("QUEUED") or one was already in flight ("ALREADY_RUNNING").
type EvaluateRepositoryLinkResponse struct {
	Status string `json:"status"`
}
