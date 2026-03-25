# Remove repositories from a project

Use the same reference (`ref`) that was used when adding it: absolute path or SSH URL.

## CLI

```bash
naoki project my-project repository remove /Users/me/src/foo
```

```bash
naoki project my-project repository remove git@github.com:org/bar.git
```

Multiple repositories in a single command:

```bash
naoki project my-project repository remove \
  /Users/me/src/foo \
  git@github.com:org/bar.git
```

## REST

```http
POST /v1/projects/my-project/repositories
Content-Type: application/json
```

```json
{
  "repositories": [
    { "ref": "/Users/me/src/foo" },
    { "ref": "git@github.com:org/bar.git" }
  ]
}
```

## Response

```
204 No Content
```
