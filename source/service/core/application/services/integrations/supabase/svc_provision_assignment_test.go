package supabase

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"naokiagents/service/core/domain/supabaseintegration"
	"naokiagents/service/core/ports/output"
)

type statusErr struct {
	code int
	msg  string
}

func (e statusErr) Error() string          { return e.msg }
func (e statusErr) HTTPStatusCode() int    { return e.code }

type provisionRepo struct {
	output.SupabaseIntegrationRepository
	assignment *supabaseintegration.Assignment
	link       *supabaseintegration.ProjectLink
	failed     string
	ready      *supabaseintegration.Branch
}

func (r *provisionRepo) GetTicketAssignmentByID(context.Context, string, string) (*supabaseintegration.Assignment, error) {
	return r.assignment, nil
}
func (r *provisionRepo) GetProjectLink(context.Context, string, string, string) (*supabaseintegration.ProjectLink, error) {
	return r.link, nil
}
func (r *provisionRepo) ConnectionTokens(context.Context, string, string, string) (output.SupabaseConnectionTokenSnapshot, error) {
	return output.SupabaseConnectionTokenSnapshot{AccessToken: "tok"}, nil
}
func (r *provisionRepo) MarkAssignmentProvisioning(context.Context, string, string) error { return nil }
func (r *provisionRepo) MarkAssignmentFailed(_ context.Context, _, _, code string) error {
	r.failed = code
	return nil
}
func (r *provisionRepo) MarkAssignmentReady(_ context.Context, _, _ string, branch supabaseintegration.Branch) error {
	r.ready = &branch
	return nil
}

type provisionClient struct {
	output.SupabaseManagementClient
	getBranch    func() (supabaseintegration.Branch, error)
	createBranch func() (supabaseintegration.Branch, error)
	updateErr    map[string]error
}

func (c *provisionClient) GetBranch(context.Context, string, string, string) (supabaseintegration.Branch, error) {
	if c.getBranch != nil {
		return c.getBranch()
	}
	return supabaseintegration.Branch{}, statusErr{code: http.StatusNotFound, msg: "missing"}
}
func (c *provisionClient) CreateBranch(context.Context, string, string, string) (supabaseintegration.Branch, error) {
	if c.createBranch != nil {
		return c.createBranch()
	}
	return supabaseintegration.Branch{}, statusErr{code: http.StatusInternalServerError, msg: "unused"}
}
func (*provisionClient) GetProjectConfig(_ context.Context, _, _, path string) (map[string]any, error) {
	return map[string]any{
		"mailer_otp_length":                   float64(6),
		"mailer_templates_magic_link_content": "{{ .Token }}",
		"site_url":                            "https://app.example",
	}, nil
}
func (c *provisionClient) UpdateProjectConfig(_ context.Context, _, _, _, path string, _ map[string]any) error {
	if c.updateErr != nil {
		for suffix, err := range c.updateErr {
			if strings.HasSuffix(path, suffix) {
				return err
			}
		}
	}
	return nil
}

func testAssignment() *supabaseintegration.Assignment {
	return &supabaseintegration.Assignment{
		ID: "asg-1", OrganizationID: "org", ProjectID: "prj",
		IntegrationResourceID: "res", TicketID: "00000000-0000-7000-8000-000000000101",
		Status: "pending",
	}
}

func testLink() *supabaseintegration.ProjectLink {
	return &supabaseintegration.ProjectLink{
		ConnectionID: "conn", RemoteProjectID: "ref0fb96bf4daacb2450",
	}
}

func healthyBranch() supabaseintegration.Branch {
	return supabaseintegration.Branch{
		ID: "br-1", Name: "naoki-00000000-0000-7000-8000-000000000101",
		ProjectRef: "ref1ebd27a250e8a1901", PreviewStatus: "ACTIVE_HEALTHY",
	}
}

func TestProvisionAssignment_SkipsAuthMirror400AndMarksReady(t *testing.T) {
	repo := &provisionRepo{assignment: testAssignment(), link: testLink()}
	client := &provisionClient{
		getBranch: func() (supabaseintegration.Branch, error) { return healthyBranch(), nil },
		updateErr: map[string]error{
			"/config/auth": statusErr{code: http.StatusBadRequest, msg: "auth 400"},
		},
	}
	svc := &service{repository: repo, client: client, secretKey: "k", keyID: "v1"}
	if err := svc.ProvisionAssignment(context.Background(), "org", "asg-1"); err != nil {
		t.Fatal(err)
	}
	if repo.failed != "" {
		t.Fatalf("failed = %q", repo.failed)
	}
	if repo.ready == nil || repo.ready.ProjectRef != "ref1ebd27a250e8a1901" {
		t.Fatalf("ready = %+v", repo.ready)
	}
}

func TestProvisionAssignment_Create402ReconcilesExistingBranch(t *testing.T) {
	gets := 0
	repo := &provisionRepo{assignment: testAssignment(), link: testLink()}
	client := &provisionClient{
		getBranch: func() (supabaseintegration.Branch, error) {
			gets++
			if gets == 1 {
				return supabaseintegration.Branch{}, statusErr{code: http.StatusNotFound, msg: "missing"}
			}
			return healthyBranch(), nil
		},
		createBranch: func() (supabaseintegration.Branch, error) {
			return supabaseintegration.Branch{}, statusErr{code: http.StatusPaymentRequired, msg: "402"}
		},
		updateErr: map[string]error{
			"/config/auth": statusErr{code: http.StatusBadRequest, msg: "auth 400"},
		},
	}
	svc := &service{repository: repo, client: client, secretKey: "k", keyID: "v1"}
	if err := svc.ProvisionAssignment(context.Background(), "org", "asg-1"); err != nil {
		t.Fatal(err)
	}
	if repo.ready == nil {
		t.Fatal("expected assignment ready after 402 create")
	}
}

func TestProvisionAssignment_SkipsAuthMirror401AndMarksReady(t *testing.T) {
	repo := &provisionRepo{assignment: testAssignment(), link: testLink()}
	client := &provisionClient{
		getBranch: func() (supabaseintegration.Branch, error) { return healthyBranch(), nil },
		updateErr: map[string]error{
			"/config/auth": statusErr{code: http.StatusUnauthorized, msg: "auth 401"},
		},
	}
	svc := &service{repository: repo, client: client, secretKey: "k", keyID: "v1"}
	if err := svc.ProvisionAssignment(context.Background(), "org", "asg-1"); err != nil {
		t.Fatal(err)
	}
	if repo.failed != "" {
		t.Fatalf("failed = %q", repo.failed)
	}
	if repo.ready == nil {
		t.Fatal("expected assignment ready after skippable auth 401")
	}
}

func TestProvisionAssignment_AuthMirror403StillFails(t *testing.T) {
	repo := &provisionRepo{assignment: testAssignment(), link: testLink()}
	client := &provisionClient{
		getBranch: func() (supabaseintegration.Branch, error) { return healthyBranch(), nil },
		updateErr: map[string]error{
			"/config/auth": statusErr{code: http.StatusForbidden, msg: "auth 403"},
		},
	}
	svc := &service{repository: repo, client: client, secretKey: "k", keyID: "v1"}
	if err := svc.ProvisionAssignment(context.Background(), "org", "asg-1"); err == nil {
		t.Fatal("expected error")
	}
	if repo.failed != "missing_permission" {
		t.Fatalf("failed = %q", repo.failed)
	}
	if repo.ready != nil {
		t.Fatal("must not mark ready")
	}
}
