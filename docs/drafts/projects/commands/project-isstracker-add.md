# Add an isstracker (remote)

## CLI

```bash
naoki project my-project isstracker add notion:00000000000000000000000000000000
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
