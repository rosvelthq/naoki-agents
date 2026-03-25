# Create a project

## CLI

```bash
naoki project create my-project --base-branch main
```

With repositories, isstrackers, and directives in a single command:

```bash
naoki project create my-project \
  --base-branch develop \
  --repository /Users/usr/foo \
  --repository git@github.com:org/bar.git \
  --isstracker notion@00000000000000000000000000000000 \
  --directive command:test_e2e "npx playwright test" \
  --directive rule:no_any "Never use the any type"
```

The `--base-branch` flag defaults to `main` when omitted.

## REST

```http
POST /v1/projects
Content-Type: application/json
```

```json
{
  "name": "my-project",
  "baseBranch": "develop",
  "repositories": [
    { "ref": "/Users/usr/foo" },
    { "ref": "git@github.com:org/bar.git" }
  ],
  "isstrackers": [
    { "ref": "notion@00000000000000000000000000000000" }
  ],
  "directives": [
    { "ref": "command:test_e2e", "content": "npx playwright test" },
    { "ref": "rule:no_any", "content": "Never use the any type" }
  ]
}
```

The `repositories`, `isstrackers`, and `directives` fields are optional.

## Response

```json
{
  "name": "my-project",
  "baseBranch": "develop",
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
  ],
  "directives": [
    {
      "kind": "command",
      "name": "test_e2e",
      "content": "npx playwright test"
    },
    {
      "kind": "rule",
      "name": "no_any",
      "content": "Never use the any type"
    }
  ]
}
```
