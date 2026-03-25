# Add directives

## CLI

```bash
naoki project my-project directive add command:test_e2e "npx playwright test"
```

```bash
naoki project my-project directive add rule:no_any "Never use the any type in TypeScript"
```

Multiple directives in a single command:

```bash
naoki project my-project directive add \
  command:test_e2e "npx playwright test" \
  command:test_unit "go test ./..." \
  convention:error_handling "Use AppError class, never throw raw Error" \
  rule:no_any "Never use the any type"
```

The ref format is `kind:name`. Valid kinds: `command`, `convention`, `rule`, `workflow`, `guide`.

For guides (longer content), use `--file` to read content from a file:

```bash
naoki project my-project directive add guide:jira --file ./jira-patterns.md
```

## REST

```http
POST /v1/projects/my-project/directives
Content-Type: application/json
```

```json
{
  "directives": [
    { "ref": "command:test_e2e", "content": "npx playwright test" },
    { "ref": "command:test_unit", "content": "go test ./..." },
    { "ref": "convention:error_handling", "content": "Use AppError class, never throw raw Error" },
    { "ref": "rule:no_any", "content": "Never use the any type" }
  ]
}
```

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

If a directive with the same `(kind, name)` already exists, its `content` is replaced.
