# Remove an isstracker from a project

Use the same reference (`ref`) that was used when adding it.

## CLI

```bash
naoki project my-project isstracker remove notion@00000000000000000000000000000000
```

## REST

```http
POST /v1/projects/my-project/isstrackers
Content-Type: application/json
```

```json
{
  "isstrackers": [
    { "ref": "notion@00000000000000000000000000000000" }
  ]
}
```

## Response

```
204 No Content
```
