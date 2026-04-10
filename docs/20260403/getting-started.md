# Getting started

This guide walks you through setting up Naoki from scratch, creating your first project, and running the worker.

## Prerequisites

- Go 1.22+
- Git
- A [DeepSeek API key](https://platform.deepseek.com/)
- A [Notion integration token](https://www.notion.so/my-integrations) (if using Notion as your issue tracker)

## 1. Build

From the repository root:

```bash
make build
```

This compiles the CLI binary to `./naoki`.

## 2. Set environment variables

Copy the example and fill in your keys:

```bash
cp .env.example .env
```

Edit `.env`:

```bash
export NAOKI_PATH="~/.naoki"
export NAOKI_ENVS__DEEPSEEK_API_KEY=sk-your-key-here
export NAOKI_ENVS__NOTION_TOKEN=secret_your-token-here
```

Then source it:

```bash
source .env
```

### Variable reference

| Variable | Required | Default | Description |
|----------|----------|---------|-------------|
| `NAOKI_PATH` | No | `~/.naoki` | Root directory for all Naoki data (database, repos, worktrees) |
| `NAOKI_ENVS__DEEPSEEK_API_KEY` | Yes (for `start`) | — | DeepSeek API key for LLM calls |
| `NAOKI_ENVS__NOTION_TOKEN` | Yes (for Notion trackers) | — | Notion integration token |
| `NAOKI_API_ADDR` | No | `:8080` | Listen address for the REST API server |

## 3. Create a project

A project groups repositories, issue trackers, and directives together.

```bash
./naoki project create my-project
```

## 4. Add repositories

Repositories are the codebases Naoki will read and write to. Pass Git URLs or local paths:

```bash
./naoki project my-project repository add git@github.com:org/repo-1.git
./naoki project my-project repository add git@github.com:org/repo-2.git
```

## 5. Add an issue tracker

Issue trackers are where Naoki picks up work. The ref format is `adapter@database_id`.

For Notion, the database ID is the 32-character hex string in the URL of your Notion database:

```
https://www.notion.so/workspace/00000000000000000000000000000000?v=...
                                 ^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^
                                 this is the database ID
```

```bash
./naoki project my-project isstracker add notion@00000000000000000000000000000000
./naoki project my-project isstracker notion@00000000000000000000000000000000 enable
```

You must **enable** a tracker after adding it. This gives you a chance to review the schema mapping before Naoki starts pulling issues from it.

## 6. Start the worker

```bash
./naoki start
```

This starts two background loops:

1. **Sync loop** — polls enabled issue trackers every 5 minutes, discovers new/changed tickets, and queues them as jobs.
2. **Processing loop** — picks jobs from the queue by priority and runs them through the 6-phase pipeline (ingestion → exploration → synthesis → planning → implementation → verification).

The worker runs until you send `SIGINT` (Ctrl+C) or `SIGTERM`. It shuts down gracefully, finishing the current job before exiting.

## Full example

Putting it all together:

```bash
# Build
make build

# Configure
export NAOKI_PATH="~/.naoki"
export NAOKI_ENVS__DEEPSEEK_API_KEY=sk-...
export NAOKI_ENVS__NOTION_TOKEN=secret_...

# Set up a project
./naoki project create naoki-test-project

./naoki project naoki-test-project repository add git@github.com:rosvelthq/naoki-test-1.git
./naoki project naoki-test-project repository add git@github.com:rosvelthq/naoki-test-2.git

./naoki project naoki-test-project isstracker add notion@DB_ID_1
./naoki project naoki-test-project isstracker notion@DB_ID_1 enable

./naoki project naoki-test-project isstracker add notion@DB_ID_2
./naoki project naoki-test-project isstracker notion@DB_ID_2 enable

# Run
./naoki start
```

Replace `DB_ID_1` and `DB_ID_2` with your actual Notion database IDs.

## Using `go run` instead of building

During development you can skip `make build` and run directly:

```bash
cd src/presentation/naoki
go run . project create my-project
go run . project my-project repository add git@github.com:org/repo.git
go run . start
```

## Data directory layout

After first run, `NAOKI_PATH` (`~/.naoki` by default) will contain:

```
~/.naoki/
├── .naoki.json                  # Path templates (auto-created)
├── naoki.db                     # SQLite database
└── user@mail.com/               # Per-account directory
    └── src/
        ├── repositories/        # Cloned repos
        │   ├── org.repo-1/
        │   └── org.repo-2/
        └── worktrees/           # Git worktrees (one per active job)
            ├── org.repo-1/
            │   └── branch-name/
            └── org.repo-2/
                └── branch-name/
```

## Next steps

- [CLI reference](./cli-reference.md) — all commands and options
- [REST API reference](./api-reference.md) — HTTP endpoints for project management
- [docs/drafts/](./drafts/) — architecture, pipeline, and adapter documentation
