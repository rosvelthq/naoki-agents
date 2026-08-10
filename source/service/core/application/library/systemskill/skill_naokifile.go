package systemskill

import (
	"fmt"
	"strings"

	"naokiagents/service/core/application/library/naokifile/completiongate"
	testworkspace "naokiagents/service/core/application/library/tools/namespaces/naokifile/workspace/testworkspace"
	validateworkspace "naokiagents/service/core/application/library/tools/namespaces/naokifile/workspace/validateworkspace"
	donetool "naokiagents/service/core/application/library/tools/namespaces/virtual/done"
	"naokiagents/service/core/domain/naokifile"
)

// naokifileAuthoring teaches an agent what the NAOKIFILE is and what changing it
// costs.
//
// Two of its rules exist because an agent asked to "migrate Node to the current
// LTS" did none of it: it never opened the file that pins the runtime, upgraded
// Node inside the live container instead, verified the version in the container
// it had just patched, and committed a package.json that now demanded a Node the
// rebuilt environment would never have. Nothing in its prompt made the runtime's
// real home visible, and nothing told it that mutating a container proves
// nothing.
//
// done is Mentions, not Tools: requiring it would keep the skill off turns that
// lack a completion gate. The gate paragraph renders only where done is mounted.
func naokifileAuthoring() Skill {
	return Skill{
		Slug:        "naokifile-authoring",
		Name:        "NAOKIFILE authoring",
		Description: "What .naoki/NAOKIFILE controls, how to change the runtime and toolchain, and how to prove a change actually holds.",
		Tools:       []string{validateworkspace.Name, testworkspace.Name},
		Mentions:    []string{donetool.Name},
		Render:      renderNaokifileAuthoring,
	}
}

func renderNaokifileAuthoring(c Ctx) string {
	var b strings.Builder

	fmt.Fprintf(&b, `%s declares how this repository is built and run: the base
image, the build steps, the environment variables and the workflow scripts. It
is the definition of the very environment you are executing in, so a bad edit
does not fail like a bad line of application code — it takes away the workspace
you would need to fix it.

Treat it as infrastructure:

- Read it before you change it, and change the least you can.
- Never edit it as a side effect of another task. If the ticket does not ask for
  it, leave it alone.
- Do not invent secrets and never echo a secret value into it.
`, completiongate.RelativePath)

	fmt.Fprintf(&b, `
**The toolchain lives here, not in the application manifests.** Language runtime
versions, system packages and CLI tools all come from this file's base image and
build steps. If the task is to change one of them — upgrade Node, add a package,
move Python versions — then %s is the file to edit. Editing
package.json, requirements.txt, go.mod or a tsconfig alone changes what the
project *claims* to need, not what the environment actually provides, and
shipping only that half leaves the project declaring a runtime it will never
get.
`, completiongate.RelativePath)

	fmt.Fprintf(&b, `
**Changes you make inside a running container do not count.** Installing a
package, unpacking a tarball into /usr/local, replacing a binary in /usr/bin —
all of it is discarded when the environment is rebuilt from %s.
Running a version command afterwards only tells you what you just did to a
container that is about to disappear. It is not evidence, and reporting it as a
completed upgrade is a false result. The change is real only once it is in this
file and the image builds from it.
`, completiongate.RelativePath)

	fmt.Fprintf(&b, `
After any edit, verify in this order:

1. `+"`%s`"+` — parses and domain-validates the file. Do
   this first; it is cheap and it reports the document hash your other results
   are pinned to.
2. `+"`%s`"+` with operation BUILD — actually builds the
   image. Passing validation only means the document is well-formed, not that it
   works. This is the only check that proves a toolchain change holds.
`, validateworkspace.Name, testworkspace.Name)

	if !naokifile.IsImplemented(naokifile.OperationSmoke) {
		fmt.Fprintf(&b, `
SMOKE, RUN and BUILD_SERVE are not executable yet. `+"`%s`"+`
will accept them and answer OPERATION_UNAVAILABLE. That is a limit of the
platform, not a problem with your document — do not work around it, and do not
claim a workflow was exercised when it was not.
`, testworkspace.Name)
	}

	if c.HasTools(donetool.Name) {
		fmt.Fprintf(&b, `
Completion is gated. If your change touches %s, `+"`%s`"+` is
refused until validation and BUILD have both succeeded for the current content.
Editing the file again moves the hash and discards those results, so verify
last: edit, validate, build, then finish. A blocked `+"`%s`"+` tells you what is
missing — satisfy it rather than working around it.
`, completiongate.RelativePath, donetool.Name, donetool.Name)
	} else {
		fmt.Fprintf(&b, `
Do not tell the user a change to %s is done until validation
and BUILD have both succeeded for the content you are leaving behind. Editing
the file again invalidates those results, so verify last: edit, validate, build,
then report.
`, completiongate.RelativePath)
	}

	b.WriteString(`
Your workspace edits are yours alone. They travel through the branch and the
pull request for this ticket; they do not touch the shared NAOKIFILE draft the
platform keeps for the repository, and nothing you do here publishes to it.

Never add .naoki/ (or broad patterns that ignore all dot dirs) to .gitignore. That
directory is versioned product contract, not cache. Hiding it breaks rebuilds and
evaluation.
`)

	return b.String()
}
