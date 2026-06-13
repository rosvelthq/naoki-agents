# Preview URL in Tracker Comment

Agregar la Vercel preview URL al comentario que Naoki publica en el
thread SYSTEM del ticket después de abrir el PR.

---

## Estado actual

Cuando un EXECUTION job termina con éxito:

1. `process` genera un `Result` con `Attempt`, `RepoKey`, `BaseBranch`, `InstallationID`
2. `publish/publish_ticketsexecution_execute.go:openOrUpdatePR` abre (o actualiza) el PR en GitHub
3. `publish/publish_ticketsexecution_execute.go:postTrackerComment` publica un comentario en el thread SYSTEM del ticket
4. `publish/library/formatter.go:FormatTrackerComment` ya renderiza `**Pull request:** <url>`

El preview URL no existe en ningún lado del sistema hoy.

---

## Plan de implementación

### 1. Configuración — env vars nuevas

Archivo: `source/service/presentation/service/.env.example`

```env
# Vercel preview — optional; when set, execution tracker comments
# include a constructed preview URL alongside the PR link.
NAOKI_VERCEL_TEAM_SLUG=
NAOKI_VERCEL_PROJECT_NAME=
```

Estas dos vars son suficientes para construir la preview URL determinísticamente. No se necesitan API keys de Vercel.

### 2. Pasar la config al publish use case

Archivo: `source/service/core/application/usecases/tickets/capabilities/ticketsexecution/publish/publish_ticketsexecution_usecase.go`

Agregar un campo `VercelPreview` al struct `UseCase`:

```go
type VercelPreviewConfig struct {
    TeamSlug    string
    ProjectName string
}

type UseCase struct {
    tickets    output.TicketRepository
    executions output.TicketExecutionRepository
    vcs        output.VCSProviderRegistry
    vercel     *VercelPreviewConfig // nil = feature deshabilitada
}
```

Actualizar `NewUseCase` para aceptar `*VercelPreviewConfig`.

### 3. Construir la preview URL

Archivo: `source/service/core/application/usecases/tickets/capabilities/ticketsexecution/publish/publish_ticketsexecution_usecase.go`

Después de `openOrUpdatePR` (línea ~109), construir la URL:

```go
previewURL := ""
if u.vercel != nil && att.BranchName != "" {
    // Vercel normaliza el branch name: lowercase, `/` → `-`, max 63 chars
    slug := vercelBranchSlug(att.BranchName)
    previewURL = fmt.Sprintf("https://%s-git-%s-%s.vercel.app",
        u.vercel.ProjectName, slug, u.vercel.TeamSlug)
}
```

Helper `vercelBranchSlug` en el mismo archivo:

```go
func vercelBranchSlug(branch string) string {
    s := strings.ToLower(branch)
    s = strings.ReplaceAll(s, "/", "-")
    s = strings.ReplaceAll(s, "_", "-")
    if len(s) > 63 {
        s = s[:63]
    }
    return s
}
```

### 4. Pasar la preview URL al formatter

Archivo: `source/service/core/application/usecases/tickets/capabilities/ticketsexecution/publish/library/formatter.go`

Modificar `FormatTrackerComment` — agregar parámetro `previewURL string`:

```go
func FormatTrackerComment(att ticketexecution.Attempt, finalMessage, prURL, previewURL string) string {
    // ... existing code ...
    if prURL != "" {
        fmt.Fprintf(&b, "**Pull request:** %s\n\n", prURL)
    }
    if previewURL != "" {
        fmt.Fprintf(&b, "**Preview:** %s\n\n", previewURL)
    }
    // ... rest ...
}
```

Actualizar la llamada en `publish_ticketsexecution_execute.go:postTrackerComment` para pasar `previewURL`.

### 5. Actualizar `postTrackerComment`

Archivo: `source/service/core/application/usecases/tickets/capabilities/ticketsexecution/publish/publish_ticketsexecution_usecase.go`

Cambiar la firma y la llamada:

```go
func (u *UseCase) postTrackerComment(ctx context.Context, att ticketexecution.Attempt, finalMessage, prURL, previewURL string) (string, error) {
    // ...
    body := FormatTrackerComment(att, finalMessage, prURL, previewURL)
    // ...
}
```

En `Execute`, pasar `previewURL`:

```go
commentID, err := u.postTrackerComment(ctx, att, cmd.Result.FinalMessage, prURL, previewURL)
```

### 6. Wiring — bootstrap

Archivo: `source/service/presentation/service/internal/bootstrap/bootstrap.go`

Leer las env vars y pasarlas al constructor:

```go
var vercelCfg *publish.VercelPreviewConfig
if slug := os.Getenv("NAOKI_VERCEL_TEAM_SLUG"); slug != "" {
    if proj := os.Getenv("NAOKI_VERCEL_PROJECT_NAME"); proj != "" {
        vercelCfg = &publish.VercelPreviewConfig{
            TeamSlug:    slug,
            ProjectName: proj,
        }
    }
}
publishUC := publish.NewUseCase(ticketRepo, execRepo, vcsRegistry, vercelCfg)
```

### 7. Tests

Archivo: `source/service/core/application/usecases/tickets/capabilities/ticketsexecution/publish/publish_ticketsexecution_test.go`

- Test existente: pasar `nil` como `VercelPreviewConfig` — sin cambios en output.
- Test nuevo: pasar config con team=`"myteam"`, project=`"myapp"`, branch=`"naoki/feat-login"` → assert que el comment contiene `**Preview:** https://myapp-git-naoki-feat-login-myteam.vercel.app`.
- Test `vercelBranchSlug`: branches con `/`, `_`, mayúsculas, >63 chars.

---

## Archivos tocados

| Archivo | Cambio |
|---|---|
| `publish/publish_ticketsexecution_usecase.go` | `VercelPreviewConfig`, wiring en constructor |
| `publish/publish_ticketsexecution_execute.go` | `vercelBranchSlug`, `postTrackerComment` |
| `publish/library/formatter.go` | `FormatTrackerComment` recibe `previewURL` |
| `publish/publish_ticketsexecution_test.go` | Tests nuevos |
| `bootstrap/bootstrap.go` | Lee env vars, pasa config |
| `.env.example` | Documenta las 2 vars nuevas |

---

## Resultado en el ticket

Antes:

```
### Naoki Execution — SUCCEEDED

<agent summary>

**Pull request:** https://github.com/org/repo/pull/42

_attempt `abc-123` • 5 iterations • 12000 tokens • $0.0340_
```

Después:

```
### Naoki Execution — SUCCEEDED

<agent summary>

**Pull request:** https://github.com/org/repo/pull/42

**Preview:** https://myapp-git-naoki-feat-login-myteam.vercel.app

_attempt `abc-123` • 5 iterations • 12000 tokens • $0.0340_
```

---

## Limitaciones

- **Una preview por repo.** Si un ticket toca múltiples repos, solo el repo del attempt actual tiene preview. Para multi-repo se necesitaría un mapa `repo → vercel project`.
- **URL construida, no verificada.** Si Vercel no está conectado al repo o el build falla, el link estará roto. Aceptable para demo.
- **Timing.** El comment se publica inmediatamente después del PR. El deploy de Vercel tarda ~30-90s. El link funciona después de que Vercel termine el build.
