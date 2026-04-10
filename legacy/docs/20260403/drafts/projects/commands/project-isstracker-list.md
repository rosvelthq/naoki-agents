# List isstrackers for a project

## CLI

```bash
naoki project my-project isstracker list
```

## REST

```http
POST /v1/projects/my-project/isstrackers
```

## Response

```json
{
  "isstrackers": [
    {
      "adapter": "notion",
      "databaseId": "00000000000000000000000000000000"
    }
  ]
}
```
