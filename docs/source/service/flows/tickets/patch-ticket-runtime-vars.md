# PATCH /v1/tickets/{ticketId}/runtime-vars

Sets ticket boot prefs used at resolve/inject: `active_value_target` and/or `active_run_mode` on `tkt_tickets`. Does not auto-reboot environments. Related overlays: [list-ticket-variable-overlays.md](./list-ticket-variable-overlays.md).

## Request body

```json
{ "value_target": "development|preview|production", "run_mode": "run|build_start" }
```

Either field may be omitted; at least one should be present (handler/use case validates).

## Handler

`handlers/tickets/variable_overlays.go` → `PatchRuntimeVars`:

- `value_target` → `runtimevars/setvaluetarget`
- `run_mode` → `runtimevars/setrunmode`

## Response

**200** `{ ticket_id, value_target, run_mode }` (current prefs after patch).
