# List repositories for a project

## CLI

```bash
naoki project my-project repository list
```

## REST

```http
POST /v1/projects/my-project/repositories
```

## Response

```json
{
  "repositories": [
    {
      "localPath": "/Users/me/src/foo",
      "remote": "git@github.com:org/foo.git"
    },
    {
      "localPath": "$NAOKI_ROOT/src/repositories/bar",
      "remote": "git@github.com:org/bar.git"
    }
  ]
}
```
