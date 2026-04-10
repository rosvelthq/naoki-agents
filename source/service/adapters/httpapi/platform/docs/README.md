# Platform API

HTTP API for authentication and project management.

**Base URL:** `http://localhost:8080` (default)

## Authentication

All `/v1/` endpoints except signup, login, and refresh require a Bearer token:

```
Authorization: Bearer <access-token>
```

Tokens are returned by signup, login, and refresh. Use the refresh endpoint to
obtain a new access token before the current one expires.

## Endpoints

### Health

| Method | Path       | Auth | Description   |
|--------|------------|------|---------------|
| GET    | `/healthz` | No   | Health check  |

### Auth

| Method | Path               | Auth | Description              |
|--------|--------------------|------|--------------------------|
| POST   | `/v1/auth/signup`  | No   | Create a new account     |
| POST   | `/v1/auth/login`   | No   | Log in with credentials  |
| POST   | `/v1/auth/refresh` | No   | Refresh an access token  |
| POST   | `/v1/auth/logout`  | Yes  | Revoke current token     |

### Projects

| Method | Path                          | Auth | Description       |
|--------|-------------------------------|------|-------------------|
| POST   | `/v1/projects`                | Yes  | Create a project  |
| POST   | `/v1/projects/list`           | Yes  | List all projects |
| POST   | `/v1/projects/{name}`         | Yes  | Get a project     |
| POST   | `/v1/projects/{name}/delete`  | Yes  | Delete a project  |

### Repositories

| Method | Path                                        | Auth | Description          |
|--------|---------------------------------------------|------|----------------------|
| POST   | `/v1/projects/{name}/repositories`          | Yes  | Add repositories     |
| POST   | `/v1/projects/{name}/repositories/list`     | Yes  | List repositories    |
| POST   | `/v1/projects/{name}/repositories/remove`   | Yes  | Remove repositories  |

### Issue Trackers

| Method | Path                                       | Auth | Description           |
|--------|---------------------------------------------|------|-----------------------|
| POST   | `/v1/projects/{name}/isstrackers`           | Yes  | Add issue trackers    |
| POST   | `/v1/projects/{name}/isstrackers/list`      | Yes  | List issue trackers   |
| POST   | `/v1/projects/{name}/isstrackers/remove`    | Yes  | Remove issue trackers |

### Directives

| Method | Path                                      | Auth | Description         |
|--------|-------------------------------------------|------|---------------------|
| POST   | `/v1/projects/{name}/directives`          | Yes  | Add directives      |
| POST   | `/v1/projects/{name}/directives/list`     | Yes  | List directives     |
| POST   | `/v1/projects/{name}/directives/remove`   | Yes  | Remove directives   |

## Request/response conventions

- All bodies are `application/json`.
- Max request body: **1 MiB**.
- Unknown JSON fields are rejected (400).
- Errors return `{ "error": "message" }`.

## Reference formats

| Resource       | Format                | Example                            |
|----------------|-----------------------|------------------------------------|
| Repository ref | local path or URL     | `/home/user/repo`, `git@github.com:org/repo.git` |
| Tracker ref    | `adapter@dashboardId` | `linear@PROJECT-123`               |
| Directive ref  | `kind:name`           | `STYLE:go-conventions`             |

## Full specification

See [openapi.yaml](./openapi.yaml) for the complete OpenAPI 3.1 schema.
