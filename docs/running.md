# How to run it

Naoki is archived, so these instructions may become outdated. Each level builds on the previous one. Run all commands from the repository root.

| Level | What you see | What you need |
|---|---|---|
| 1. The API | The service, the database and the development UI | Git, Go 1.25 or later, Node.js 20.17+ or 22.13+, Docker and Supabase CLI 2.108 or later |
| 2. The sessions | The agent working on a repository | Also a GitHub App and a model key |
| 3. The microVMs | Each environment in its own virtual machine | Also a Linux host with KVM |

## 1. The API

1. Copy the configuration and start Supabase.

   ```bash
   cp source/service/presentation/service/.env.example.yaml \
      source/service/presentation/service/.env
   supabase start
   supabase status -o env
   ```

2. Set these values in the `.env` YAML before starting the API.

   | Value | What to put |
   |---|---|
   | `EXTERNALS.SUPABASE.PUBLISHABLE_KEY` | `PUBLISHABLE_KEY` from `supabase status` |
   | `EXTERNALS.SUPABASE.SECRET_KEY` | `SECRET_KEY` from `supabase status` |
   | `INTERNAL.ENVIRONMENT.PROVIDER` | `""`. With Docker turned on, the service needs a GitHub App. |
   | `INTERNAL.AUTH.PASSWORD_LOGIN_ENABLED` | `"true"` |

3. Start the API.

   ```bash
   go run -C scripts/service/start . --minimal
   ```

4. In another terminal, load the sample data and start the Workbench.

   ```bash
   go run -C scripts/service/seed . demo
   npm install --prefix source/service/presentation/service/workbench
   go run -C scripts/service/workbench .
   ```

   Open `http://localhost:5173`. In the top right, open the **Anonymous** menu and choose **Authenticate**, then **Password**.
   Use `user1@example.com` as both email and password and click **Sign in**. Then pick the **UOne** organization in the same menu.

## 2. The sessions

1. Add `"insecure-registries": ["127.0.0.1:11032"]` to the Docker Engine configuration and restart Docker.

2. In `.env`, set `INTERNAL.ENVIRONMENT.PROVIDER` to `docker` and `INTERNAL.SESSIONS.ENABLED` to `"true"`.
   Configure a provider key and put a model from that provider, as `provider/model`,
   in `INTERNAL.SESSIONS.DEFAULT_MODEL` and `INTERNAL.LLM.DEFAULT_MODEL`.
   Fill in `INTERNAL.SECRETS.PROJECT.KEY` to encrypt stored secrets.
   Generate `INTERNAL.ENVIRONMENT.SESSION_SECRET` with `openssl rand -hex 32`.

3. Set up the [GitHub App](source/service/presentation/service/configuration.md#github-app).
   Install the App on GitHub and give it access to the repository you want to link.
   For [user OAuth](source/service/presentation/service/configuration.md#github-oauth-user), fill in the four values under `EXTERNALS.GITHUB.OAUTH`.
   Copy `CLIENT_ID` and `CLIENT_SECRET` from GitHub. Register `http://localhost:5173/integrations/github/oauth/callback` on GitHub and use the same URL in `REDIRECT_URL`.
   Generate `STATE_SECRET` with `openssl rand -hex 32`.

4. Stop the level 1 API with `Ctrl+C` and start it again. The command checks the configuration and starts the supporting services, including the local registry.

   ```bash
   go run -C scripts/service/start .
   ```

5. Select the **UOne** organization in the Workbench. Open `/integrations/github/oauth` and start the authorization with **Connect GitHub**.
   Choose the installation and the repository, select **UOne Project** and press **Link to project**.

6. Wait until the repository image builds successfully. Open **UOne Tracker** inside **UOne Project** and press **New session**.

## 3. The microVMs

1. Prepare the Linux node with KVM following the [guest image requirements](../source/metalnode/README.md#guest-owned-images-naoki_guest_disks1).
   If the API runs on another host, [configure `NAOKI_NODE_API_TOKENS_FILE`](../source/metalnode/README.md#api-auth) and set `NAOKI_NODE_API_AUTH=required` before starting the node. Set `NAOKI_METALNODE_ADDR` explicitly to restrict the listening address.
   From the root of the Linux checkout, with the settings from the guide exported, build and start the node.

   ```bash
   go build -C source/metalnode -o "$PWD/nknode" .
   NAOKI_METALNODE_ROOTFS="$PWD/source/metalnode/rootfs" NAOKI_GUEST_DISKS=1 ./nknode serve
   ```

2. In the `.env` YAML, change `INTERNAL.ENVIRONMENT.PROVIDER` to `microvm` and put the node URL in `INTERNAL.ENVIRONMENT.MICROVM.NODE_URL`.
   When authentication is required, set `INTERNAL.ENVIRONMENT.MICROVM.NODE_TOKEN` to the token for this API.

3. In `INTERNAL.OCI.REGISTRY`, put the address of an OCI registry that both the API and the node can reach.
   If they are on different machines, the node cannot use the level 2 registry at `127.0.0.1:11032`.
   If the registry uses HTTPS, set `INTERNAL.OCI.REGISTRY_PLAIN_HTTP` to `"0"`.
   To build the images on the node, set `INTERNAL.OCI.IMAGE_BUILD_IMPL` to `microvm`.

4. Leave the level 2 supporting services running, stop the API and start it with the new YAML.

   ```bash
   go run -C scripts/service/start . --skip-preflight
   ```

## Before exposing it to a network

- The node can run commands in its VMs. By default it listens on `127.0.0.1:8090` without authentication. Setting `NAOKI_NODE_API_AUTH=required` changes the default to `:8090` on all interfaces. Set `NAOKI_METALNODE_ADDR` to restrict it.
- The local image registry asks for no password. That is why it also listens only on the local machine.
- The autonomous flows are off by default. When turned on, they can open pull requests on their own.

## What was tested before publishing

In December 2026, we tested level 1 from a clean checkout and confirmed that the database, API, Workbench and sign-in worked. For level 3, we ran a Vite project in a microVM and accessed it through the proxy. We ran sessions in production on microVMs. We did not repeat the level 2 Docker setup from this checkout.
