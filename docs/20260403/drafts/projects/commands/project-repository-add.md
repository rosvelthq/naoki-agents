# Add repositories

## CLI

```bash
naoki project my-project repository add /Users/usr/foo
```

```bash
naoki project my-project repository add git@github.com:org/bar.git
```

Two repositories in a single command (one local, one via SSH):

```bash
naoki project my-project repository add \
  /Users/usr/foo \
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
    { "ref": "/Users/usr/foo" },
    { "ref": "git@github.com:org/bar.git" }
  ]
}
```

## Response

```json
{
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
}
```
