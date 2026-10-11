package environments

import (
	"context"
	"fmt"
	"strings"

	"naokiagents/service/core/ports/output"
)

// previewManagedFiles are tracked files that the Next.js preview boot rewrites in
// place: next.config gets the environment-specific allowedDevOrigins/serverActions
// origins, package.json gets the 0.0.0.0 dev bind, and Next itself reformats
// tsconfig.json and appends .next/dev types on the first build. They must run
// patched for the preview to be reachable, but they must never enter a commit —
// next.config alone pins the ephemeral environment id, so committing it would
// point the base branch at one dead environment's host for everyone else.
var previewManagedFiles = []string{
	"next.config.ts",
	"next.config.js",
	"next.config.mjs",
	"package.json",
	"tsconfig.json",
}

// IgnorePreviewManagedEdits hides the boot patches from git so the agent's
// `git add`/`git commit`/`git diff` — and the execution publish's `git add -A` —
// never sweep them into the branch. `skip-worktree` leaves the file on disk (the
// preview keeps reading it) while telling git to treat it as unchanged, and the
// bit also masks edits made after it is set, so setting it here — before the
// build step runs — covers Next's later tsconfig rewrite too.
//
// Scoped to Next.js repositories, mirroring the patch's own guard: only there
// does the preview manage these files, so only there is masking a package.json
// edit the right trade rather than a surprise.
func IgnorePreviewManagedEdits(ctx context.Context, env output.Environment, workingDir string) error {
	ws := strings.TrimSpace(workingDir)
	if ws == "" {
		return nil
	}
	// node -e exits 0 only for a Next.js project; `|| exit 0` turns "not Next" (or
	// an unreadable package.json) into a clean no-op instead of a boot failure.
	script := `set -e
node -e 'const fs=require("fs");let p;try{p=JSON.parse(fs.readFileSync("package.json","utf8"))}catch(e){process.exit(1)}process.exit((p.dependencies&&p.dependencies.next)||(p.devDependencies&&p.devDependencies.next)?0:1)' || exit 0
for f in ` + strings.Join(previewManagedFiles, " ") + `; do
  if git ls-files --error-unmatch "$f" >/dev/null 2>&1; then
    git update-index --skip-worktree "$f" || true
  fi
done`
	res, err := env.Exec(ctx, []string{"/bin/sh", "-c", script}, ws)
	if err != nil {
		return err
	}
	if res.ExitCode != 0 {
		return fmt.Errorf("ignore preview-managed edits exit %d: %s", res.ExitCode, strings.TrimSpace(res.Stderr))
	}
	return nil
}
