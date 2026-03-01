# Scripts

## codara

Builds and runs the Codara CLI from the repo root (so `go.work` and module replace directives resolve correctly), then runs the **temporary binary** from whatever directory you called `codara` from.

### Alias (add to `~/.zshrc` or `~/.bashrc`)

```bash
alias codara="/Users/me/src/codara-pocs/codara-agents/scripts/codara.sh"
```

Or as a function (same behavior, no script path in your config; shell stays in your cwd):

```bash
codara() {
  (cd /Users/me/src/codara-pocs/codara-agents && go build -o /tmp/codara ./presentation) && /tmp/codara "$@"
}
```
