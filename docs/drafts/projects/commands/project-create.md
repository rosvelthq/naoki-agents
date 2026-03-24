# Create a project

## CLI

```bash
naoki project create my-project
```

With repositories and isstrackers in a single command:

```bash
naoki project create my-project \
  --repository /Users/usr/foo \
  --repository git@github.com:org/bar.git \
  --isstracker notion@00000000000000000000000000000000
```

## REST

```http
POST /v1/projects
Content-Type: application/json
```

```json
{
  "name": "my-project",
  "repositories": [
    { "ref": "/Users/usr/foo" },
    { "ref": "git@github.com:org/bar.git" }
  ],
  "isstrackers": [
    { "ref": "notion@00000000000000000000000000000000" }
  ]
}
```

The `repositories` and `isstrackers` fields are optional.

## Response

```json
{
  "name": "my-project",
  "repositories": [
    {
      "localPath": "/Users/usr/foo",
      "remote": "git@github.com:org/foo.git"
    },
    {
      "localPath": "/Users/usr/naoki-agents/src/repositories/bar",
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
