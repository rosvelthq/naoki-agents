# REST API reference

The API server exposes project management endpoints over HTTP. Start it with:

```bash
cd src/presentation/api
go run .
```

Listens on `NAOKI_API_ADDR` (default `:8080`).

All request and response bodies are JSON. Endpoints return `200` on success and `4xx`/`5xx` with `{"error": "message"}` on failure.

---

## Projects

### Create a project

```
POST /v1/projects
```

```json
{
  "name": "my-project",
  "baseBranch": "main",
  "repositories": [
    { "ref": "git@github.com:org/repo.git" }
  ],
  "isstrackers": [
    { "ref": "notion@DB_ID" }
  ],
  "directives": [
    { "ref": "rule:no_any", "content": "Do not use any types" }
  ]
}
```

Only `name` is required. Repositories, trackers, and directives are optional and can be added later.

### List projects

```
POST /v1/projects
```

Send an empty body (or no body) to list all projects.

### Show a project

```
POST /v1/projects/{name}
```

### Delete a project

```
DELETE /v1/projects/{name}
```

---

## Repositories

### Add repositories

```
POST /v1/projects/{name}/repositories
```

```json
{
  "refs": [
    { "ref": "git@github.com:org/repo.git" }
  ]
}
```

### List repositories

```
POST /v1/projects/{name}/repositories
```

Send an empty body to list.

### Remove repositories

```
POST /v1/projects/{name}/repositories/remove
```

```json
{
  "refs": [
    { "ref": "git@github.com:org/repo.git" }
  ]
}
```

---

## Issue trackers

### Add issue trackers

```
POST /v1/projects/{name}/isstrackers
```

```json
{
  "refs": [
    { "ref": "notion@00000000000000000000000000000000" }
  ]
}
```

### List issue trackers

```
POST /v1/projects/{name}/isstrackers
```

Send an empty body to list.

### Remove issue trackers

```
POST /v1/projects/{name}/isstrackers/remove
```

```json
{
  "refs": [
    { "ref": "notion@00000000000000000000000000000000" }
  ]
}
```

---

## Directives

### Add directives

```
POST /v1/projects/{name}/directives
```

```json
{
  "directives": [
    { "ref": "command:test", "content": "go test ./..." },
    { "ref": "rule:no_any", "content": "Do not use any types" }
  ]
}
```

### List directives

```
POST /v1/projects/{name}/directives/list
```

```json
{
  "kind": "command"
}
```

`kind` is optional. Omit it to list all directives.

### Remove directives

```
POST /v1/projects/{name}/directives/remove
```

```json
{
  "refs": [
    { "ref": "command:test" }
  ]
}
```
