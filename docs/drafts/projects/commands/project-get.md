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
  ]
}
```
