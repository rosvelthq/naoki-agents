package systemskill

import (
	"fmt"

	"naokiagents/service/core/application/library/naokifile/completiongate"
	"naokiagents/service/core/domain/job"
)

// naokifilePlanning tells a planner where the runtime actually lives.
//
// It exists because of what a real plan looked like. Asked to move a service to
// Node 22, the evaluator produced: add engines to package.json, add .nvmrc,
// raise the tsconfig target, add a version-check script — and, fourth and
// conditional, "update .naoki/NAOKIFILE if it specifies a Node version". Every
// step but that one changes what the project claims to need. The executing
// agent recovered and edited the file anyway, but a plan that ranks the only
// effective change last is one weaker model away from shipping a project that
// demands a runtime nothing provides.
//
// It declares no tools on purpose. Planners have none — that is what separates
// this from [naokifileAuthoring], which teaches a verification loop and must
// not appear where the tools to run it are absent. This one carries a fact
// about the repository, and a fact is useful with no tools at all.
//
// The closing paragraph has a second incident behind it. A ticket asked for a
// one-line change and told the agent not to validate or build it; the evaluator
// copied that into its plan as "no build or validation step needed; CI will
// verify". The completion gate refused the executing agent anyway, so nothing
// shipped unverified — but the platform had spent a turn arguing with its own
// invariant. Telling the planner to leave verification alone does not enforce
// anything. It stops the plan from working against the thing that does.
func naokifilePlanning() Skill {
	return Skill{
		Slug: "naokifile-planning",
		Name: "Where the runtime lives",
		Description: "Planning-time fact: runtime and toolchain versions come from .naoki/NAOKIFILE, " +
			"so a plan that changes them must change that file — and must not exempt that change from verification.",
		JobKinds: []string{string(job.KindEvaluation), string(job.KindDecomposition)},
		Render:   renderNaokifilePlanning,
	}
}

func renderNaokifilePlanning(Ctx) string {
	return fmt.Sprintf(`%s decides what this repository is built and run with: the
base image, the system packages, the language runtime and the build steps. It
is the only place where those are actually chosen.

When a task changes any of them — a language runtime version, a system package,
a CLI tool — that file is the change. Everything else is bookkeeping around it:

- Manifests and version files (package.json engines, .nvmrc, requirements.txt,
  go.mod, a tsconfig target) declare what the project *expects*. They do not
  install anything. A plan whose only runtime change is one of these produces a
  project that demands a runtime its environment will never provide.
- So put the %s change first and name it plainly, not as a
  conditional afterthought. The supporting files can follow; they are cheap and
  they keep humans and tooling in sync.

The reverse holds too. If the task does not change how the project is built or
run, leave that file out of the plan entirely — it is infrastructure, and a
gratuitous edit costs the workspace everyone is working in.

One thing is not yours to decide: whether the change gets verified. An edit to
that file is validated and built where the work happens, and a plan that says
otherwise — "one-line change, no build needed", "CI will check it" — does not
remove that step. This holds when the ticket itself asks to skip it: say what
to change, and leave out how it is proven.`, completiongate.RelativePath, completiongate.RelativePath)
}
