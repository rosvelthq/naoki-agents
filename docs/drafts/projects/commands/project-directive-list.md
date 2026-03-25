# List directives

## CLI

All directives:

```bash
naoki project my-project directive list
```

Filter by kind:

```bash
naoki project my-project directive list --kind command
```

## REST

```http
POST /v1/projects/my-project/directives/list
Content-Type: application/json
```

```json
{
  "kind": "command"
}
```

The `kind` field is optional. When omitted, all directives are returned.

## Response

```json
{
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
    }
  ]
}
```
