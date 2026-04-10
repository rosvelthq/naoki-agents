# Roadmap: Split Naoki Agents into API Service + API Client

## Goal
Split the current system into two deployable products with clear ownership:

- `api-service`: server-side source of truth for accounts, projects, issues, and agent orchestration.
- `api-client`: local distribution that runs close to developer workspaces (CLI, local tools, git, local orchestration).

## Service Boundaries

### api-service (server)
Owns:
- Authentication and organization/project ownership
- Issue ingestion/sync and canonical issue state
- Job lifecycle and persistence
- Event production/consumption contracts
- Agent execution policies and global configuration

Provides:
- HTTP API for client interactions
- Event channel contracts for async workflows
- Stable schemas and versioned endpoints

### api-client (local dist)
Owns:
- Local execution entrypoints (CLI / local runtime)
- Workspace and git operations
- Local tool execution (filesystem, shell, web, MCP tools)
- Local orchestration against service APIs/events

Consumes:
- `api-service` HTTP APIs
- Event channel streams and acknowledgments

## Proposed Architecture

### api-service layout
- `src/service/adapters/httpapi/platform`
- `src/service/adapters/eventchannel/*`
- `src/service/adapters/issuetracker/*`
- `src/service/adapters/issuestore/*`
- `src/service/adapters/projectregistry/*`
- `src/service/adapters/jobqueue/*`
- `src/service/source/{application,domain,ports}`

### api-client layout
- `src/client/adapters/cli/platform`
- `src/client/adapters/apiservice/platform`
- `src/client/adapters/workspace/git`
- `src/client/adapters/toolprovider/*`
- `src/client/adapters/resolutionengine/*`
- `src/client/source/{application,domain,ports}`

## Contracts First
Define and freeze these contracts before broad refactors:

1. HTTP API surface between client and service
2. Event payload schema (job lifecycle, issue updates, agent output)
3. Auth/session model for local client against service
4. Error model and retry semantics

## Migration Phases

1. Boundary definition
- Document ownership and dependency rules
- Tag existing modules as `service-owned`, `client-owned`, or `shared`

2. Contract extraction
- Add explicit interfaces and DTO mappings for client<->service contracts
- Add contract tests for payload compatibility

3. Package split
- Move service modules under `src/service/*`
- Move client modules under `src/client/*`
- Keep shared kernels minimal and explicit

4. Runtime wiring
- Bootstrap independent binaries for service and client
- Ensure client can run locally and talk to service endpoints

5. Hardening
- End-to-end tests for sync, orchestration, retries, and failure recovery
- Versioning strategy for client/service compatibility

## Initial Deliverables for PR #23 Stream
- Architecture roadmap document (this file)
- Follow-up PRs in this stream should include:
  - directory scaffolding for `src/service` and `src/client`
  - extracted contracts (HTTP/events)
  - first client-service integration path
