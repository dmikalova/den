# Paseo

Paseo is the agent orchestrator on den. It runs coding agents (Claude Code and
Antigravity CLI) in work trees and serves a web UI. The design is in Notion.

den runs two instances. They use the same image, with separate credentials and
separate state.

| Instance     | URL                                | Local port | Use               |
| ------------ | ---------------------------------- | ---------- | ----------------- |
| `paseo`      | `https://paseo.den.mklv.tech`      | `6767`     | personal projects |
| `paseo-work` | `https://paseo-work.den.mklv.tech` | `6768`     | work projects     |

The local port listens on 127.0.0.1 only. Caddy is the path in. To connect
the app with a direct connection, use the instance host, port `443`, and
"Use SSL". Port 6767 or 6768 from another machine refuses the connection.

The image is `ghcr.io/dmikalova/paseo`. It is upstream Paseo plus the agent
CLIs and the tools for the standard project check. The
[paseo repo](https://github.com/dmikalova/paseo) builds it.

## Storage

Each instance follows the [storage areas](storage.md). The container uses the
default paths. The bind mounts put each path in the correct area.

| Path in the container          | Path on den                       | Backup |
| ------------------------------ | --------------------------------- | ------ |
| `/home/paseo`                  | `/srv/appdata/<instance>`         | yes    |
| `/home/paseo/.paseo/worktrees` | `/srv/cache/<instance>/worktrees` | no     |
| `/workspace`                   | `/srv/cache/<instance>/workspace` | no     |
| `/home/paseo/.cache`           | `/srv/cache/<instance>/cache`     | no     |
| `/home/paseo/.paseo/models`    | `/srv/cache/models/<instance>`    | no     |

The work trees are not backed up. Agents push often, and den can clone again.

The quadlet maps `dmikalova` to UID 1000 in the container, which is the image
user `paseo`. Thus the files on den are owned by `dmikalova`.

## Containers

Agents run `docker` and `podman` in the container. This is rootless podman in
the rootless Paseo container. The image side is in the Containers section of
the paseo repo README. The den side is
`mgmt/user/files/containers/systemd/paseo.container.d/20-nested-podman.conf`.
mgmt writes it into the drop-in folder of each instance. It changes the shared
hardening in these ways:

- It adds `/dev/fuse` for `fuse-overlayfs`.
- It adds the default podman capabilities to the bounding set. The image
  entrypoint clears the ambient set, so Paseo and the agents have no effective
  capabilities.
- It turns off `NoNewPrivileges`, so `newuidmap` gets its file capabilities.
- It unmasks `/proc` and turns off the SELinux label.

All of this stays in the user namespace of `dmikalova`. Root in an inner
container is a subordinate ID of `dmikalova` on den. The images are in
`/srv/cache/<instance>/cache/containers`, with no backup. Files there belong
to subordinate IDs. To remove them, use `podman unshare rm -rf <path>`.

## Secrets

A quadlet cannot use `LoadCredential=`, and rootless podman cannot read
`/run/den/secrets`. `den-user-env.service` is a root unit that closes this
gap:

1. It loads the credentials that its unit file names.
2. It writes `/run/den-env/<instance>.env`. The file is on tmpfs, is owned by
   `dmikalova`, and has mode `0600`.
3. The quadlet reads the file with `EnvironmentFile=`.

The values are in `secrets/paseo.sops.json` in the infrastructure repo. `DM_`
is the personal instance and `GS_` is the work instance. The infrastructure
repo copies them into the `den-host` secret:

| Key in `paseo.sops.json`     | Key in `den-host`                    | Variable in the container       |
| ---------------------------- | ------------------------------------ | ------------------------------- |
| `DM_PASSWORD`                | `PASEO_PASSWORD`                     | `PASEO_PASSWORD`                |
| `DM_CLAUDE_CODE_OAUTH_TOKEN` | `PASEO_CLAUDE_CODE_OAUTH_TOKEN`      | `CLAUDE_CODE_OAUTH_TOKEN`       |
| `DM_GH_TOKEN`                | `PASEO_GH_TOKEN`                     | `GH_TOKEN`                      |
| `DM_NOTION_TOKEN`            | `PASEO_NOTION_TOKEN`                 | `NOTION_TOKEN`                  |
| `DM_ANTHROPIC_API_KEY`       | `PASEO_ANTHROPIC_API_KEY`            | `PASEO_SETUP_ANTHROPIC_API_KEY` |
| `DM_MKLV_TECH_TOKEN_AGENT`   | `PASEO_TASKS_TOKEN`                  | `TASKS_TOKEN`                   |
| `GS_PASSWORD`                | `PASEO_WORK_PASSWORD`                | `PASEO_PASSWORD`                |
| `GS_CLAUDE_CODE_OAUTH_TOKEN` | `PASEO_WORK_CLAUDE_CODE_OAUTH_TOKEN` | `CLAUDE_CODE_OAUTH_TOKEN`       |
| `GS_GH_TOKEN`                | `PASEO_WORK_GH_TOKEN`                | `GH_TOKEN`                      |
| `GS_NOTION_TOKEN`            | `PASEO_WORK_NOTION_TOKEN`            | `NOTION_TOKEN`                  |

- `PASEO_PASSWORD` is the password for the web UI.
- `CLAUDE_CODE_OAUTH_TOKEN` comes from `claude setup-token`. It uses the
  subscription.
- `GH_TOKEN` is a fine-grained personal access token. Give it access to only
  the repositories that the instance works on. git uses it through
  `gh auth git-credential`.
- `NOTION_TOKEN` is a Notion internal integration token. The image adds the
  Notion MCP server to Claude Code and to `agy` with it. Share each page that
  agents need with the integration. If the value is empty, the instance has no
  Notion server.

- `TASKS_TOKEN` is for the tracker at `tasks.mklv.tech`, for the personal
  instance only. It is a personal token of `login.mklv.tech` with the scope
  `tasks:agents`. The user makes and revokes it on `login.mklv.tech/account`.
- `PASEO_SETUP_GCP_KEY` is the key of the `paseo-reader` service account, for
  the personal instance only. With it, `gcloud` and `bq` read logs, metrics,
  Cloud Run services, DNS records, the billing export and the two private
  KeyForge buckets (see [Bucket access](#bucket-access)). The account cannot
  change anything, and it cannot read secrets. The `den/secrets`
  stack of the infrastructure repo makes the key, and `den-host` gets it as
  `PASEO_GCP_KEY`. To replace the key, apply that stack with
  `-replace=google_service_account_key.paseo_reader`.
- `PASEO_SETUP_ANTHROPIC_API_KEY` is a Claude Console API key, for the personal
  instance only. It spends the monthly API credit of the plan. An empty value
  turns the `credit` provider off.

The commit signing key is a den secret, not a Paseo secret. Other systems can
use the same key. It is the `id_dmikalova` SSH key in `secrets/ssh.sops.json`
in the infrastructure repo. Both instances get the same key:

| Key in `ssh.sops.json` | Key in `den-host`              | Variable in the container            |
| ---------------------- | ------------------------------ | ------------------------------------ |
| `private_key_base64`   | `DMIKALOVA_SSH_KEY`            | `PASEO_SETUP_SIGNING_KEY`            |
| `passphrase`           | `DMIKALOVA_SSH_KEY_PASSPHRASE` | `PASEO_SETUP_SIGNING_KEY_PASSPHRASE` |

- The key is base64, because `den-user-env` refuses a value with a new line.
- The key has a passphrase. The image entrypoint removes the passphrase from a
  copy of the key in `/tmp`, which is tmpfs. The key without a passphrase
  never goes to the disk.
- GitHub shows a commit as verified only if the commit email is a verified
  email of the `dmikalova` account.

To add a key, add it to the `den-host` secret and to `den-user-env.service`.
Then bump the version of `den-user-env-units` in `mgmt/main.mcl`.

### Bucket access

The agents of the personal instance read `gs://mklv-keyforge-cards` and
`gs://mklv-keyforge-data` all the time. They can write only while you permit
it. The design is in ADR 0008 of the infrastructure repo.

1. The agent asks for write access. It says what it will change.
2. Open the access on your computer: `paseo-write 2h`. The maximum is 24 hours.
3. The agent adds
   `--impersonate-service-account=paseo-writer@mklv-infrastructure.iam.gserviceaccount.com`
   to each `gcloud storage` command that writes.
4. The access closes at the end time. To close it before that, run
   `paseo-write off`. A token that an agent already has works for up to
   1 hour more.

`paseo-write status` shows the end time, or `closed`. The write access covers
`raw/` in the first bucket and all of the second bucket.

### Logs of den

The agents of the personal instance read the logs of the services on den. They
cannot open the journal. `paseo-logs.timer` copies the last day of each log to
`/srv/cache/paseo/cache/den-logs` every 5 minutes. In the container, that
folder is `~/.cache/den-logs`, with one file for each service:

```sh
tail -n 50 ~/.cache/den-logs/keyforge-data.log
```

- The list of the services is in
  `mgmt/user/files/scripts/paseo-logs.sh`. To give the agents another log, add
  its unit there. Do not add `paseo-work`.
- `den-reconcile.log` has the user layer of the reconcile. The system layer is
  in the system journal, and the agents do not get it.
- Do not log a secret in a service on the list.
- To copy the logs now, run `systemctl --user start paseo-logs.service`.

### Rotate a token

1. Change the value in `secrets/paseo.sops.json` and apply the infrastructure
   repo.
2. Fetch the secret again and write the env files:

   ```sh
   sudo systemctl restart den-secrets.service den-user-env.service
   ```

3. Restart the instance:

   ```sh
   systemctl --user restart paseo.service
   ```

## Threads

A thread is one agent that works across repos. See the
[paseo README](https://github.com/dmikalova/paseo#threads-plugin).
`PASEO_THREADS_MERGE` in the quadlet sets how a thread lands its work:

| Instance     | Value          | Result                                                       |
| ------------ | -------------- | ------------------------------------------------------------ |
| `paseo`      | `push`         | The thread pushes to the default branch after its review     |
| `paseo-work` | `pull_request` | The thread opens a pull request, and a person merges it      |

## Update the image

Renovate opens a pull request after the paseo repo releases an image. Merge the
pull request at any time. `den-reconcile` writes the new quadlet files and
ends, so the deploy in GitHub Actions does not wait for the agents.

`paseo-image.timer` looks for a new image every 5 minutes. It pulls the image,
and it restarts an instance when none of its agents works. A turn, a helper and
a command in the background all count as work. While it waits, it writes the
number of agents to the journal:

```sh
journalctl --user -u paseo-image -n 5
```

An agent that waits for an answer or a permission does not hold the update for
more than 10 minutes. The restart removes the open question, and Paseo tells
the agent to ask it again. A question card of the Threads plugin stays open
during a restart.

A thread that waits for an event with `wait_for` does not hold the update. The
Threads plugin keeps the wait, and continues it after the restart.

There is no time limit. To restart at once, for example when a stuck agent
holds the update, run `systemctl --user restart paseo.service`. Paseo then
continues the turns that ran.

For a change to a `.container` file that keeps the image tag, bump the
`quadlets` version in `mgmt/user/main.mcl` and in
`mgmt/user/files/scripts/quadlets.sh`.

## Log in to Antigravity

Google AI Pro plans work only in the Antigravity CLI (`agy`). Gemini CLI
stopped serving these plans on 2026-06-18. The image setup installs `agy` in
the agent home. The login cannot be automated. Run this once for each instance
from a computer that has SSH access to den:

```sh
ssh -t den podman exec -it paseo /home/paseo/.local/bin/agy
```

For the work instance, use `paseo-work` in place of `paseo`.

1. Select "Google OAuth".
2. Open the URL in a browser and log in.
3. Paste the code back into the terminal.
4. Press Ctrl+C two times.

The credentials are in `~/.gemini/oauth_creds.json` in the agent home, which
is backed up.

## Local models

The `local` provider runs Claude Code against
[llama-swap](../mgmt/user/files/containers/systemd/llama-swap.container) on
den. llama-swap binds `127.0.0.1:11434` on den only. In each instance,
`Network=pasta:-T,11434` forwards `127.0.0.1:11434` in the container to that
port on den. llama-swap passes the Anthropic messages API through to
llama-server, so Claude Code needs no proxy.

- `PASEO_SETUP_LOCAL_URL` sets the llama-swap URL.
- `PASEO_SETUP_LOCAL_MODELS` sets the model list. The first model is the
  default. Today it is `flint`, the model of the `flint-local` profile and
  the default of a build helper.
- `PASEO_SETUP_LOCAL_CONTEXT` sets the context, 196608 tokens. It must be the
  same as the `-c` of the model in
  [config.yaml](../mgmt/user/files/llama-swap/config.yaml).
- The provider has no web search and no web fetch.

llama-swap starts a model at its first request and stops it after 30 idle
minutes. Flint uses 18 GiB of the 20 GiB card while it is loaded. The two
Paseo instances share it, one turn at a time.

To add a model:

1. Add it to `models` in `mgmt/user/files/llama-swap/config.yaml`.
2. Add its download to `mgmt/user/files/scripts/quadlets.sh`, with a pinned
   revision and hash.
3. Add it to `PASEO_SETUP_LOCAL_MODELS` in both `.container` files.
