# Get a project

## CLI

```bash
naoki project my-project show
```

## REST

```http
POST /v1/projects/my-project
```

## Response

```json
{
  "name": "my-project",
  "baseBranch": "develop",
  "repositories": [
    {
      "localPath": "/Users/me/src/foo",
      "remote": "git@github.com:org/foo.git"
    },
    {
      "localPath": "$NAOKI_ROOT/src/repositories/bar",
      "remote": "git@github.com:org/bar.git"
    }
  ],
  "isstrackers": [
    {
      "adapter": "notion",
      "databaseId": "00000000000000000000000000000000"
    }
  ],
  "directives": [
    {
      "kind": "command",
      "name": "test_e2e",
      "content": "npx playwright test"
    },
    {
      "kind": "command",
      "name": "test_unit",
      "content": "go test ./..."
    },
    {
      "kind": "convention",
      "name": "error_handling",
      "content": "Use AppError class, never throw raw Error"
    },
    {
      "kind": "rule",
      "name": "no_any",
      "content": "Never use the any type"
    },
    {
      "kind": "workflow",
      "name": "deploy",
      "content": "Merge to develop triggers staging deploy via GitHub Actions"
    }
  ]
}
```
