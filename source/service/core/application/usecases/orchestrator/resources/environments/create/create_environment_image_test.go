package create

import (
	"context"
	"errors"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/application/services/environments/environmentimages"
	"naokiagents/service/core/application/services/environments/execworkspace"
	"naokiagents/service/core/application/services/jobdispatch"
	"naokiagents/service/core/application/usecases/testutil"
	"naokiagents/service/core/domain/environment"
	"naokiagents/service/core/domain/job"
	"naokiagents/service/core/domain/naokifile"
	"naokiagents/service/core/domain/repoimagebuild"
	"naokiagents/service/core/domain/ticket"
	"naokiagents/service/core/domain/tickettracker"
	"naokiagents/service/core/domain/vcs"
	"naokiagents/service/core/ports/output"
)

func TestCreate_RefreshesStoredDigestFromFingerprintTag(t *testing.T) {
	fresh := "sha256:" + strings.Repeat("c", 64)
	var lookedUp string
	builder := &testutil.MockImageBuilder{ResolveFn: func(_ context.Context, fp string) (string, bool, error) {
		lookedUp = fp
		return "registry.example/environments@" + fresh, true, nil
	}}
	uc, stored, lifecycle, _ := imageCreateFixture(builder, &testutil.MockJobQueue{})
	resp, err := uc.Execute(context.Background(), Command{TicketID: "ticket-1"})
	if err != nil || resp.Status != string(environment.StatusBooting) {
		t.Fatalf("response=%+v error=%v", resp, err)
	}
	if lookedUp != stored.Fingerprint || stored.Digest != fresh || lifecycle.request.ImageDigest != fresh || lifecycle.calls.Load() != 1 {
		t.Fatalf("fingerprint=%q stored=%+v provision=%+v calls=%d", lookedUp, stored, lifecycle.request, lifecycle.calls.Load())
	}
}

func TestCreate_MissingImageConcurrentRequestsEnqueueOneEvaluation(t *testing.T) {
	var mu sync.Mutex
	storedJobs := map[string]job.Job{}
	// Both requests see no active evaluation before either can insert one.
	// Exercise the queue's atomic idempotency contract, not a process-local lock.
	var reads atomic.Int32
	bothRead := make(chan struct{})
	queue := &testutil.MockJobQueue{
		ListByKeysFn: func(_ context.Context, keys []string, active bool) ([]job.Job, error) {
			if len(keys) != 1 || keys[0] != job.RepositoryKey("repo-1") || !active {
				t.Errorf("keys=%v active=%v", keys, active)
			}
			if reads.Add(1) == 2 {
				close(bothRead)
			}
			<-bothRead
			return nil, nil
		},
		EnqueueFn: func(_ context.Context, j job.Job) (job.Job, error) {
			mu.Lock()
			defer mu.Unlock()
			if existing, ok := storedJobs[j.Idempotency]; ok {
				return existing, nil
			}
			storedJobs[j.Idempotency] = j
			return j, nil
		},
	}
	builder := &testutil.MockImageBuilder{ResolveFn: func(context.Context, string) (string, bool, error) { return "", false, nil }}
	uc, _, lifecycle, _ := imageCreateFixture(builder, queue)
	var wg sync.WaitGroup
	for range 2 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			resp, err := uc.Execute(context.Background(), Command{TicketID: "ticket-1"})
			if err != nil || resp.Status != "PREPARING" || resp.ID != "" {
				t.Errorf("response=%+v error=%v", resp, err)
			}
		}()
	}
	wg.Wait()
	if lifecycle.calls.Load() != 0 || len(storedJobs) != 1 {
		t.Fatalf("provisions=%d jobs=%+v", lifecycle.calls.Load(), storedJobs)
	}
	for _, j := range storedJobs {
		if j.Kind != job.KindNaokifileEvaluation || j.OrganizationID != "org-1" || j.LockKey != "org:org-1:repo:repo-1" {
			t.Fatalf("evaluation job=%+v", j)
		}
	}
}

func TestCreate_MissingImageReusesActiveManualEvaluation(t *testing.T) {
	for _, status := range []job.Status{job.StatusQueued, job.StatusRunning} {
		t.Run(string(status), func(t *testing.T) {
			queue := &testutil.MockJobQueue{
				ListByKeysFn: func(context.Context, []string, bool) ([]job.Job, error) {
					return []job.Job{{Kind: job.KindNaokifileEvaluation, OrganizationID: "org-1", Status: status, Idempotency: "manual-retry"}}, nil
				},
				EnqueueFn: func(context.Context, job.Job) (job.Job, error) {
					t.Fatal("enqueued despite an active evaluation")
					return job.Job{}, nil
				},
			}
			builder := &testutil.MockImageBuilder{ResolveFn: func(context.Context, string) (string, bool, error) { return "", false, nil }}
			uc, _, lifecycle, _ := imageCreateFixture(builder, queue)
			resp, err := uc.Execute(context.Background(), Command{TicketID: "ticket-1"})
			if err != nil || resp.Status != "PREPARING" || lifecycle.calls.Load() != 0 {
				t.Fatalf("response=%+v err=%v", resp, err)
			}
		})
	}
}

func TestCreate_ResolveFailureDoesNotEnqueueOrProvision(t *testing.T) {
	failure := errors.New("registry unauthorized")
	queue := &testutil.MockJobQueue{EnqueueFn: func(context.Context, job.Job) (job.Job, error) {
		t.Fatal("enqueued on registry error")
		return job.Job{}, nil
	}}
	builder := &testutil.MockImageBuilder{ResolveFn: func(context.Context, string) (string, bool, error) { return "", false, failure }}
	uc, _, lifecycle, _ := imageCreateFixture(builder, queue)
	_, err := uc.Execute(context.Background(), Command{TicketID: "ticket-1"})
	if !errors.Is(err, failure) || lifecycle.calls.Load() != 0 {
		t.Fatalf("err=%v provisions=%d", err, lifecycle.calls.Load())
	}
}

func TestCreate_PersistenceAndEnqueueFailuresDoNotProvision(t *testing.T) {
	for _, operation := range []string{"persist", "enqueue"} {
		t.Run(operation, func(t *testing.T) {
			failure := errors.New(operation + " failed")
			queue := &testutil.MockJobQueue{EnqueueFn: func(context.Context, job.Job) (job.Job, error) { return job.Job{}, failure }}
			builder := &testutil.MockImageBuilder{ResolveFn: func(context.Context, string) (string, bool, error) {
				return "registry.example/environments@sha256:" + strings.Repeat("c", 64), operation == "persist", nil
			}}
			uc, _, lifecycle, builds := imageCreateFixture(builder, queue)
			builds.MarkSucceededFn = func(context.Context, string, string) error { return failure }
			_, err := uc.Execute(context.Background(), Command{TicketID: "ticket-1"})
			if !errors.Is(err, failure) || lifecycle.calls.Load() != 0 {
				t.Fatalf("err=%v provisions=%d", err, lifecycle.calls.Load())
			}
		})
	}
}

func imageCreateFixture(builder output.ImageBuilder, queue output.JobQueue) (*UseCase, *repoimagebuild.Build, *imageLifecycle, *testutil.MockRepoImageBuildRepository) {
	stored := &repoimagebuild.Build{ID: "build-1", RepositoryID: "repo-1", Fingerprint: "sha256:" + strings.Repeat("b", 64), Digest: "sha256:" + strings.Repeat("a", 64), Status: repoimagebuild.StatusSucceeded}
	lifecycle := &imageLifecycle{}
	builds := &testutil.MockRepoImageBuildRepository{
		GetLatestFn:     func(context.Context, string) (*repoimagebuild.Build, error) { copy := *stored; return &copy, nil },
		MarkSucceededFn: func(_ context.Context, _, digest string) error { stored.Digest = digest; return nil },
	}
	uc := NewUseCase(Config{},
		&testutil.MockTicketRepository{GetByIDFn: func(context.Context, string) (*ticket.Ticket, error) {
			return &ticket.Ticket{ID: "ticket-1", TicketTrackerID: "tracker-1"}, nil
		}},
		&testutil.MockTicketTrackerRepository{GetByIDFn: func(context.Context, string) (*tickettracker.TicketTracker, error) {
			return &tickettracker.TicketTracker{ProjectID: "project-1", OrganizationID: "org-1"}, nil
		}},
		&testutil.MockVCSRepositoryLinkRepository{ListByProjectWithRepoFn: func(context.Context, string) ([]vcs.RepositoryLinkWithRepo, error) {
			return []vcs.RepositoryLinkWithRepo{{Link: vcs.RepositoryLink{DefaultBranch: "main"}, Repository: vcs.Repository{ID: "repo-1", FullName: "acme/repo", InstallationID: "inst-1"}}}, nil
		}},
		execworkspace.NewService(
			&testutil.MockVCSInstallationRepository{GetByIDFn: func(context.Context, string) (*vcs.Installation, error) {
				return &vcs.Installation{InstallationRID: "rid-1"}, nil
			}},
			&testutil.MockVCSProviderRegistry{ForInstallationFn: func(context.Context, string) (output.VCSProvider, error) { return &testutil.MockVCSProvider{}, nil }},
			builds,
			imageWorkspace{}, &testutil.MockNaokifileParser{ParseFn: func(context.Context, []byte) (naokifile.ParseResult, error) { return naokifile.ParseResult{}, nil }},
			imageProjects{}), lifecycle, environmentimages.NewService(builder, builds, queue, jobdispatch.New(queue, nil)),
	)
	return uc, stored, lifecycle, builds
}

type imageLifecycle struct {
	interfaces.EnvironmentLifecycleService
	calls   atomic.Int32
	request interfaces.EnvironmentProvisionRequest
}

func (l *imageLifecycle) Provision(_ context.Context, req interfaces.EnvironmentProvisionRequest) (*environment.Environment, error) {
	l.calls.Add(1)
	l.request = req
	return &environment.Environment{ID: "env-1", TicketID: req.TicketID, ProjectID: req.ProjectID, Status: environment.StatusBooting}, nil
}

type imageWorkspace struct{}

func (imageWorkspace) Resolve(context.Context, string) (*interfaces.ResolvedFile, error) {
	return &interfaces.ResolvedFile{}, nil
}

type imageProjects struct{ interfaces.ProjectsService }

func (imageProjects) ResolveRuntime(context.Context, interfaces.ResolveRuntimeInput) (*interfaces.ResolvedRuntime, error) {
	return &interfaces.ResolvedRuntime{}, nil
}

func TestCreate_ResolvesEveryWorkspaceBeforeRequestingRebuilds(t *testing.T) {
	for _, failSecond := range []bool{false, true} {
		t.Run(map[bool]string{false: "secondary image missing", true: "registry error prevents enqueue"}[failSecond], func(t *testing.T) {
			failure := errors.New("registry unavailable")
			var lookedUp []string
			var queued []job.Job
			queue := &testutil.MockJobQueue{EnqueueFn: func(_ context.Context, j job.Job) (job.Job, error) { queued = append(queued, j); return j, nil }}
			builder := &testutil.MockImageBuilder{ResolveFn: func(_ context.Context, fp string) (string, bool, error) {
				lookedUp = append(lookedUp, fp)
				if failSecond && fp == "fp-secondary" {
					return "", false, failure
				}
				if !failSecond && fp == "fp-primary" {
					return "registry.example/environments@sha256:" + strings.Repeat("c", 64), true, nil
				}
				return "", false, nil
			}}
			uc, _, lifecycle, _ := imageCreateFixture(builder, queue)
			uc.links = &testutil.MockVCSRepositoryLinkRepository{ListByProjectWithRepoFn: func(context.Context, string) ([]vcs.RepositoryLinkWithRepo, error) {
				return []vcs.RepositoryLinkWithRepo{
					{Repository: vcs.Repository{ID: "primary", FullName: "acme/primary", InstallationID: "inst-1"}},
					{Repository: vcs.Repository{ID: "secondary", FullName: "acme/secondary", InstallationID: "inst-1"}},
				}, nil
			}}
			builds := &testutil.MockRepoImageBuildRepository{GetLatestFn: func(_ context.Context, repo string) (*repoimagebuild.Build, error) {
				return &repoimagebuild.Build{ID: "build-" + repo, RepositoryID: repo, Fingerprint: "fp-" + repo, Digest: "sha256:" + strings.Repeat("a", 64), Status: repoimagebuild.StatusSucceeded}, nil
			}}
			uc.workspaces = execworkspace.NewService(
				&testutil.MockVCSInstallationRepository{GetByIDFn: func(context.Context, string) (*vcs.Installation, error) {
					return &vcs.Installation{InstallationRID: "rid-1"}, nil
				}},
				&testutil.MockVCSProviderRegistry{ForInstallationFn: func(context.Context, string) (output.VCSProvider, error) { return &testutil.MockVCSProvider{}, nil }},
				builds,
				imageWorkspace{}, &testutil.MockNaokifileParser{ParseFn: func(context.Context, []byte) (naokifile.ParseResult, error) { return naokifile.ParseResult{}, nil }},
				imageProjects{},
			)
			uc.images = environmentimages.NewService(builder, builds, queue, jobdispatch.New(queue, nil))
			resp, err := uc.Execute(context.Background(), Command{TicketID: "ticket-1"})
			if len(lookedUp) != 2 || lifecycle.calls.Load() != 0 {
				t.Fatalf("lookups=%v provisions=%d", lookedUp, lifecycle.calls.Load())
			}
			if failSecond {
				if !errors.Is(err, failure) || len(queued) != 0 {
					t.Fatalf("err=%v queued=%+v", err, queued)
				}
			} else if err != nil || resp.Status != "PREPARING" || len(queued) != 1 || queued[0].LockKey != "org:org-1:repo:secondary" {
				t.Fatalf("response=%+v err=%v queued=%+v", resp, err, queued)
			}
		})
	}
}
