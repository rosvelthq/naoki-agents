# List projects

## CLI

```bash
naoki project list
```

## REST

```http
POST /v1/projects
```

## Response

```json
{
  "projects": [
    {
      "name": "my-project",
      "repositories": 2,
      "isstrackers": 1
    }
  ]
}
```
