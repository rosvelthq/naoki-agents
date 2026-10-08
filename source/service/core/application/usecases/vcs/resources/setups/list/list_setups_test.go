package list

import (
	"context"
	"testing"

	"naokiagents/service/core/domain/job"
	"naokiagents/service/core/domain/naokifile"
	"naokiagents/service/core/domain/project"
	"naokiagents/service/core/domain/repoimagebuild"
	"naokiagents/service/core/domain/vcs"
	"naokiagents/service/core/ports/output"
)

type setupProjects struct{ output.ProjectRepository }

func (setupProjects) GetByID(context.Context, string) (*project.Project, error) {
	return &project.Project{ID: "prj-1"}, nil
}

type setupRows struct {
	output.VCSLinkSetupRepository
	rows []vcs.LinkSetup
}

func (s setupRows) ListByProject(context.Context, string, int) ([]vcs.LinkSetup, error) {
	return s.rows, nil
}

type setupLinks struct {
	output.VCSRepositoryLinkRepository
	rows []vcs.RepositoryLinkWithRepo
}

func (l setupLinks) ListByProjectWithRepo(context.Context, string) ([]vcs.RepositoryLinkWithRepo, error) {
	return l.rows, nil
}

type setupNaokifiles struct {
	output.NaokifileRepository
	status naokifile.WorkspaceStatus
	err    string
}

func (n setupNaokifiles) ListWorkspacesByRepoIDs(_ context.Context, ids []string) (map[string]output.NaokifileWorkspace, error) {
	out := map[string]output.NaokifileWorkspace{}
	for _, id := range ids {
		out[id] = output.NaokifileWorkspace{RepoID: id, Status: n.status, LastError: n.err}
	}
	return out, nil
}

type setupBuilds struct {
	output.RepoImageBuildRepository
	build *repoimagebuild.Build
}

func (b setupBuilds) GetLatest(context.Context, string) (*repoimagebuild.Build, error) {
	return b.build, nil
}

type setupJobs struct {
	output.JobQueue
	status job.Status
}

func (j setupJobs) GetByID(_ context.Context, id string) (*job.Job, error) {
	return &job.Job{ID: id, Status: j.status}, nil
}

var linkedRepo = []vcs.RepositoryLinkWithRepo{{
	Link:       vcs.RepositoryLink{ID: "link-1"},
	Repository: vcs.Repository{ID: "repo-1", FullName: "acme/my-app"},
}}

func run(t *testing.T, setup vcs.LinkSetup, ws setupNaokifiles, build *repoimagebuild.Build, jobStatus job.Status) []Setup {
	t.Helper()
	uc := NewUseCase(setupProjects{}, setupRows{rows: []vcs.LinkSetup{setup}}, setupLinks{rows: linkedRepo}, ws, setupBuilds{build: build}, setupJobs{status: jobStatus})
	resp, err := uc.Execute(context.Background(), Command{ProjectID: "prj-1"})
	if err != nil {
		t.Fatal(err)
	}
	return resp.Setups
}

func TestExecute_StageBeforeTheLinkComesFromTheJob(t *testing.T) {
	got := run(t, vcs.LinkSetup{ID: "s", Stage: vcs.LinkSetupInstalling, JobID: "j"}, setupNaokifiles{}, nil, job.StatusRunning)
	if len(got) != 1 || got[0].Stage != StageInstalling {
		t.Fatalf("got %+v, want installing", got)
	}
}

func TestExecute_JobThatEndedSilentlyIsAFailure(t *testing.T) {
	got := run(t, vcs.LinkSetup{ID: "s", Stage: vcs.LinkSetupQueued, JobID: "j"}, setupNaokifiles{}, nil, job.StatusFinished)
	if got[0].Stage != StageFailed || got[0].Error != stoppedMessage {
		t.Fatalf("got %+v, want failed with %q", got[0], stoppedMessage)
	}
}

func TestExecute_FailureKeepsItsReason(t *testing.T) {
	got := run(t, vcs.LinkSetup{ID: "s", Stage: vcs.LinkSetupFailed, Error: "repository name already exists"}, setupNaokifiles{}, nil, job.StatusFinished)
	if got[0].Stage != StageFailed || got[0].Error != "repository name already exists" {
		t.Fatalf("got %+v", got[0])
	}
}

func TestExecute_AfterTheLinkTheImageBuildDecides(t *testing.T) {
	linked := vcs.LinkSetup{ID: "s", Stage: vcs.LinkSetupLinked, LinkID: "link-1"}
	evaluating := setupNaokifiles{status: naokifile.WorkspaceStatusEvaluating}
	cases := []struct {
		name  string
		ws    setupNaokifiles
		build *repoimagebuild.Build
		want  Stage
	}{
		{"evaluation queued, no build yet", evaluating, nil, StageEvaluating},
		{"image building", evaluating, &repoimagebuild.Build{Status: repoimagebuild.StatusBuilding}, StageBuildingImage},
		{"image built, check pending", evaluating, &repoimagebuild.Build{Status: repoimagebuild.StatusSucceeded, SmokeStatus: repoimagebuild.SmokeStatusPending}, StageVerifyingImage},
		{"check failed", evaluating, &repoimagebuild.Build{Status: repoimagebuild.StatusSucceeded, SmokeStatus: repoimagebuild.SmokeStatusFailed, SmokeFailedIn: "SETUP", SmokeExitCode: 1}, StageFailed},
		{"build failed", evaluating, &repoimagebuild.Build{Status: repoimagebuild.StatusFailed, Error: "npm ci failed"}, StageFailed},
		{"runnable", setupNaokifiles{status: naokifile.WorkspaceStatusRunnable}, nil, StageReady},
		{"evaluation failed", setupNaokifiles{status: naokifile.WorkspaceStatusFailed, err: "no RUN script"}, nil, StageFailed},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := run(t, linked, tc.ws, tc.build, job.StatusFinished)
			if got[0].Stage != tc.want {
				t.Fatalf("stage = %s, want %s", got[0].Stage, tc.want)
			}
			if got[0].RepoFullName != "acme/my-app" {
				t.Fatalf("repo = %q", got[0].RepoFullName)
			}
			if tc.want == StageFailed && got[0].Error == "" {
				t.Fatal("a failure must say why")
			}
		})
	}
}

func TestExecute_RemovedLinkIsNotReported(t *testing.T) {
	got := run(t, vcs.LinkSetup{ID: "s", Stage: vcs.LinkSetupLinked, LinkID: "gone"}, setupNaokifiles{}, nil, job.StatusFinished)
	if len(got) != 0 {
		t.Fatalf("got %+v, want nothing", got)
	}
}
