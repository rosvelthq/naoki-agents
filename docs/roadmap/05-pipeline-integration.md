# Phase 5: Pipeline Integration

Switch the agent pipeline to consume issues from the internal tracker instead of reading directly from remote trackers.

## Goal

The pipeline no longer calls `FetchAssignedIssues` on remote adapters. It reads from the internal store via `NextProcessable`. This fully decouples execution from external APIs.

## Current flow (before)

```
SyncWorker → remote.FetchAssignedIssues() → JobQueue.Enqueue()
IssueWorker → JobQueue.Dequeue() → ProcessIssue (carries remote external_id)
Pipeline phases → remote.GetIssue(), remote.UpdateStatus(), remote.AddComment()
```

## New flow (after)

```
SyncWorker → remote.FetchAssignedIssues() → InboundSync → Internal Tracker
IssueWorker → InternalTracker.NextProcessable() → ProcessIssue (carries internal issue ID)
Pipeline phases → InternalTracker.Get(), InternalTracker.TransitionStatus()
OutboundSync → remote.UpdateStatus(), remote.AddComment()
```

## Changes

### ProcessIssue use case

- Receives an internal issue ID instead of an external ID
- Reads issue details from internal store
- Updates status in internal store (`todo → in_progress`)
- On completion: transitions to `done` in internal store, outbound sync propagates

### IssueWorker

- Polls `NextProcessable(projectID)` instead of dequeuing from JobQueue
- The JobQueue still exists for execution tracking (job = one pipeline run for one issue)
- Job references `internal_issue_id` instead of `external_id`

### Pipeline phases

- Ingestion reads from internal issue (title, description, labels — all local)
- Comments and status updates write to internal store
- No direct remote tracker calls inside the pipeline

### Clarification loop

- Agent writes clarification questions to internal issue comments
- Outbound sync pushes the question to the remote tracker
- Inbound sync picks up the human's response
- Agent reads the response from the internal issue

## Tasks

- [ ] Refactor `ProcessIssue` to use internal issue ID
- [ ] Refactor `IssueWorker` to poll from internal tracker
- [ ] Update Job entity: `internal_issue_id` field replaces direct tracker reference
- [ ] Remove direct remote tracker calls from pipeline phases
- [ ] Wire clarification loop through internal store + sync
- [ ] Integration test: full pipeline reading from internal tracker
