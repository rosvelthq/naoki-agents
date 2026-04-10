# Remove directives

## CLI

```bash
naoki project my-project directive remove command:test_e2e
```

Multiple directives in a single command:

```bash
naoki project my-project directive remove \
  command:test_e2e \
  rule:no_any
```

## REST

```http
POST /v1/projects/my-project/directives/remove
Content-Type: application/json
```

```json
{
  "directives": [
    { "ref": "command:test_e2e" },
    { "ref": "rule:no_any" }
  ]
}
```

## Response

```
204 No Content
```
