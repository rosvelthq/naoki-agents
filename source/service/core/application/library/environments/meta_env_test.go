package environments

import (
	"testing"

	"naokiagents/service/core/domain/naokifile"
)

func TestApplyMetaEnv_InjectsAll(t *testing.T) {
	t.Parallel()
	env := map[string]string{"FOO": "bar"}
	ApplyMetaEnv(env, MetaEnvInput{
		TicketID:   "t-1",
		BranchBase: "main",
		BranchHead: "naoki/exec/t-1/1",
	})
	if env[MetaEnvTicketID] != "t-1" {
		t.Fatalf("ticket = %q", env[MetaEnvTicketID])
	}
	if env[MetaEnvBranchBase] != "main" {
		t.Fatalf("base = %q", env[MetaEnvBranchBase])
	}
	if env[MetaEnvBranchHead] != "naoki/exec/t-1/1" {
		t.Fatalf("head = %q", env[MetaEnvBranchHead])
	}
	if env["FOO"] != "bar" {
		t.Fatalf("unrelated key mutated: %q", env["FOO"])
	}
}

func TestApplyMetaEnv_NoTicketWritesNothing(t *testing.T) {
	t.Parallel()
	env := map[string]string{}
	ApplyMetaEnv(env, MetaEnvInput{
		BranchBase: "main",
		BranchHead: "naoki/exec/x/1",
	})
	if len(env) != 0 {
		t.Fatalf("expected empty env without ticket, got %#v", env)
	}
}

func TestApplyMetaEnv_DoesNotOverwriteExisting(t *testing.T) {
	t.Parallel()
	env := map[string]string{
		MetaEnvTicketID:   "overlay-ticket",
		MetaEnvBranchBase: "develop",
	}
	ApplyMetaEnv(env, MetaEnvInput{
		TicketID:   "platform-ticket",
		BranchBase: "main",
		BranchHead: "naoki/exec/platform-ticket/1",
	})
	if env[MetaEnvTicketID] != "overlay-ticket" {
		t.Fatalf("ticket overwritten: %q", env[MetaEnvTicketID])
	}
	if env[MetaEnvBranchBase] != "develop" {
		t.Fatalf("base overwritten: %q", env[MetaEnvBranchBase])
	}
	if env[MetaEnvBranchHead] != "naoki/exec/platform-ticket/1" {
		t.Fatalf("head = %q", env[MetaEnvBranchHead])
	}
}

func TestApplyMetaEnv_NilEnv(t *testing.T) {
	t.Parallel()
	ApplyMetaEnv(nil, MetaEnvInput{TicketID: "t-1"})
}

func TestApplyMetaEnv_SkipsBlankOptionalBranches(t *testing.T) {
	t.Parallel()
	env := map[string]string{}
	ApplyMetaEnv(env, MetaEnvInput{TicketID: "t-1"})
	if env[MetaEnvTicketID] != "t-1" {
		t.Fatalf("ticket = %q", env[MetaEnvTicketID])
	}
	if _, ok := env[MetaEnvBranchBase]; ok {
		t.Fatal("blank base must not be written")
	}
	if _, ok := env[MetaEnvBranchHead]; ok {
		t.Fatal("blank head must not be written")
	}
}

func TestEnvValuesWithMeta_CopiesAndInjects(t *testing.T) {
	t.Parallel()
	base := map[string]string{"FOO": "1", MetaEnvTicketID: "overlay"}
	got := EnvValuesWithMeta(base, MetaEnvInput{
		TicketID:   "platform",
		BranchBase: "main",
		BranchHead: "naoki/exec/platform/1",
	})
	if got["FOO"] != "1" || got[MetaEnvTicketID] != "overlay" {
		t.Fatalf("got %#v", got)
	}
	if got[MetaEnvBranchBase] != "main" || got[MetaEnvBranchHead] != "naoki/exec/platform/1" {
		t.Fatalf("branches %#v", got)
	}
	if _, ok := base[MetaEnvBranchBase]; ok {
		t.Fatal("base map must not be mutated")
	}
}

func TestEnvValuesWithMeta_NilBase(t *testing.T) {
	t.Parallel()
	got := EnvValuesWithMeta(nil, MetaEnvInput{TicketID: "t-1", BranchBase: "main"})
	if got[MetaEnvTicketID] != "t-1" || got[MetaEnvBranchBase] != "main" {
		t.Fatalf("got %#v", got)
	}
}

// Regression: shellsteps interpolate only EnvValues — META must be in that map
// or ${nki.meta.*} becomes empty before the container env can help.
func TestEnvValuesWithMeta_ShellstepsInterpolation(t *testing.T) {
	t.Parallel()
	values := EnvValuesWithMeta(nil, MetaEnvInput{
		TicketID:   "t-99",
		BranchBase: "main",
		BranchHead: "naoki/exec/t-99/1",
	})
	raw := FlattenNkiSugar(`echo ${nki.meta.ticket_id} ${nki.meta.branch_base} ${nki.meta.branch_head}`)
	got, gaps := naokifile.Interpolate(raw, []map[string]string{values})
	want := "echo t-99 main naoki/exec/t-99/1"
	if got != want {
		t.Fatalf("got %q want %q", got, want)
	}
	if len(gaps) != 0 {
		t.Fatalf("unexpected gaps: %v", gaps)
	}
}
