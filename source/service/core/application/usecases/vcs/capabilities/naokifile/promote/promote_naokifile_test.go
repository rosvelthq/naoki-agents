package promote_test

import (
	"testing"

	promotionlib "naokiagents/service/core/application/library/naokifilepromotion"
	"naokiagents/service/core/domain/naokifile"
)

func TestAssertPromotableRequiresBuildReady(t *testing.T) {
	t.Parallel()
	rev := &naokifile.Revision{ID: "rev-1"}
	head := &naokifile.Head{HeadRevisionID: "rev-1"}
	err := promotionlib.AssertPromotable(rev, head, nil, naokifile.Naokifile{
		Compiler: "1.0",
		Tag:      "v1",
		Image: naokifile.Image{
			Name: "naoki/x", Base: "alpine:3.20", Workdir: "/app", Cmd: []string{"sh"},
			Build:  naokifile.Script{{Kind: naokifile.ActionRun, Run: "true"}},
			Verify: naokifile.Script{{Kind: naokifile.ActionRun, Run: "true"}},
		},
		Workflows: naokifile.Workflows{Scripts: map[string]naokifile.Script{
			naokifile.SetupScriptName: {{Kind: naokifile.ActionRun, Run: "true"}},
			naokifile.RunScriptName:   {{Kind: naokifile.ActionRun, Run: "true"}},
		}},
	})
	if err == nil {
		t.Fatal("expected not ready without BUILD evaluation")
	}
}

func TestHeadBranchUsesRevisionPrefix(t *testing.T) {
	t.Parallel()
	got := promotionlib.HeadBranch("01234567-abcd-efgh")
	if got != "naoki/naokifile/01234567" {
		t.Fatalf("unexpected branch: %s", got)
	}
}
