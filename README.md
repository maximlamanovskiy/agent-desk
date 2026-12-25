# Agent Desk

Agent Desk is a local dashboard for Codex on macOS and Linux. It runs as a single executable. The dashboard opens in English by default. Use the language control in the top bar to switch to Russian. Agent Desk saves the choice in the profile database and uses it in both agterm and the browser, even after a restart. Project documentation is always in English.

For reproducible builds, use the Go version in `go.mod` and golangci-lint 2.16.0. The ncruces Go driver includes SQLite, so you do not need a separate database service or system bindings through CGo. Agent Desk embeds HTMX 2.0.8 from the `htmx.org` package. Its license is in `internal/web/assets`.

## Install with Homebrew

On macOS and Linux (arm64 and amd64), run these commands without `sudo`.

```sh
brew install maximlamanovskiy/tap/agent-desk
type -a agent-desk
```

If an older copy appears first, put `$(brew --prefix)/bin` before its directory in the `PATH` for both your terminal and Codex. If Agent Desk already uses this profile, stop the old service before you start the new one.

```sh
brew services start agent-desk
agent-desk status
agent-desk open questions
```

On Linux, `brew services` requires systemd. If you do not have systemd, run `agent-desk serve` in a separate terminal. By default, the service does not start threads or send messages to Codex.

To configure a personal service, add one `NAME=value` entry per line to `~/.homebrew/services/agent-desk.env`. If you set `HOMEBREW_USER_CONFIG_HOME`, use that directory in place of `~/.homebrew`. Run `brew services restart agent-desk` to apply the changes.

### Codex plugin

Homebrew installs the plugin files. If you have not enabled the plugin, run the following commands. If you already enabled it from another directory, do not enable a second copy.

```sh
codex plugin marketplace add "$(brew --prefix agent-desk)/libexec"
codex plugin add agent-desk@agent-desk-local
```

Codex can save a path that includes a version number. To keep the marketplace available after upgrades, run `echo "$(brew --prefix agent-desk)/libexec"`. In `~/.codex/config.toml`, set `source` under `[marketplaces.agent-desk-local]` to the absolute path that the command prints.

At the start of each session, the plugin reminds the agent how to ask questions and manage assignments. You can omit `requestId` from MCP calls. For most tools, retries with identical arguments generate the same UUID. For `create_resource` and `acquire_resource`, each omitted ID starts a fresh attempt. To replay either operation, supply the same UUID from the first call onward.

The service checks Codex processes every 30 seconds. If a process exits without a `SessionEnd` event, the service marks the connection as offline and keeps the assignment history.

### Upgrade

```sh
brew update
brew upgrade agent-desk
brew services restart agent-desk
```

To stop the service and disable automatic startup, run `brew services stop agent-desk`.

## Builds and releases

GitHub Actions runs CI when you push to a branch or open or update a pull request. CI checks formatting and runs `go vet`, the tests and golangci-lint. To download a build, sign in to GitHub, open **Actions → CI** and select a successful run. Under **Artifacts** at the bottom of the page, select `agent-desk-<SHA>`. Extract the ZIP file and select the archive for your system. The executable is in the archive's `bin` directory. GitHub keeps the artifact for seven days.

Run `make dist` to build archives for macOS and Linux on amd64 and arm64 in `bin/dist/dev`. To check release filenames locally, run `VERSION=v0.1.0 make dist`. This command does not create a tag or publish files. From the build directory, verify the checksums with `shasum -a 256 -c SHA256SUMS` or `sha256sum -c SHA256SUMS`.

Pushing a tag such as `v1.2.3` starts the same checks and build. The Release workflow verifies the checksums and the commit that the tag points to, then uploads the archives to GitHub Releases. Tags with a suffix such as `v1.2.3-rc.1` create a prerelease. The macOS builds are unsigned and have not undergone Apple notarization.

Each archive contains `README.md`, `LICENSE`, `THIRD_PARTY_NOTICES`, the plugin marketplace in `.agents`, the Codex plugin in `plugins` and the executable in `bin`. On a Mac with Apple silicon, select `darwin-arm64`. On an Intel Mac, select `darwin-amd64`. Install the executable from `bin` as `agent-desk` in a directory on your `PATH`. Keep the extracted directory to install the local plugin.

## Linux

Run `make linux` to build for both architectures. The executables `bin/agent-desk-linux-amd64` and `bin/agent-desk-linux-arm64` include the dashboard and SQLite. You do not need a system SQLite library. Run `make linux-dist` to add archives for both architectures and a `SHA256SUMS` file to `bin`. Each archive includes the executable, local plugin marketplace, Codex plugin and these instructions.

On a system with systemd and a graphical session, run the following commands from the project root or the extracted archive. Check that `bin` contains the executable for your architecture.

```sh
(
  set -eu
  case "$(uname -m)" in
    x86_64) arch=amd64 ;;
    aarch64|arm64) arch=arm64 ;;
    *) echo "Unsupported architecture" >&2; exit 1 ;;
  esac
  install -Dm755 "bin/agent-desk-linux-$arch" "$HOME/.local/bin/agent-desk"
  export PATH="$HOME/.local/bin:$PATH"
  units="${XDG_CONFIG_HOME:-$HOME/.config}/systemd/user"
  mkdir -p "$units"
  agent-desk systemd > "$units/agent-desk.service"
  systemctl --user daemon-reload
  systemctl --user enable --now agent-desk.service
)
```

Add `~/.local/bin` to the `PATH` for your graphical session and Codex. After startup, run `agent-desk status` and `agent-desk doctor`. The command `agent-desk open questions` calls `xdg-open`. You need a browser that can open HTML files. The service passes a single-use link through a file with mode `0600` in `XDG_RUNTIME_DIR` or a temporary directory. It deletes the file after one minute. Diagnostics show the registered `codex://` handler and whether `xdg-open`, `agtermctl` and `systemctl` are available.

The default profile is in `$XDG_DATA_HOME/agent-desk` or `~/.local/share/agent-desk`. The `AGENT_DESK_PROFILE` variable takes precedence. The client, plugin and service must use the same path. To start the service manually without systemd, run `agent-desk serve`.

In **Sessions**, use **Rename** to update the thread title in Codex. The panel checks for external title changes every 10 seconds while open. It uses the Codex title or agent nickname, then the launch name, then the project and a short ID. Open **Session details** to copy the full ID. Synchronization requires a validated personal or isolated Codex profile and is disabled in simulation mode. Read-only panels cannot rename threads.

Thread creation and notification delivery are off by default. To enable them in a personal profile, first configure the Codex CLI, plugin and hooks. Then set these variables before you generate the service file.

```sh
export AGENT_DESK_PERSONAL=1
export AGENT_DESK_CWD_ROOT="$HOME/Projects"
export AGENT_DESK_LAUNCH=desktop
export AGENT_DESK_QUEUE=local
```

Use an existing project root. Regenerate the service file, then run `systemctl --user daemon-reload` and `systemctl --user restart agent-desk.service`. To open a thread in the app, you need a registered `codex://` handler. To start a thread through the Linux port of agterm, verify separately that you have a compatible `agtermctl` and support for HTML panels. The systemd installation leaves keyboard shortcuts unchanged.

## Run in isolation

```sh
make build
export PATH="$PWD/bin:$PATH"
export AGENT_DESK_PROFILE="$(mktemp -d /tmp/desk.XXXXXX)"
agent-desk serve &
desk_pid=$!
agent-desk status
agent-desk doctor
agent-desk open questions
```

Wait for the socket to become available before you open the page. When you finish, run `kill "$desk_pid"` to stop only the process you started. On macOS, the default profile is in `~/Library/Application Support/agent-desk`. Do not use the active agent-questions dashboard directory for tests. The process needs a private directory with mode `0700` and a path short enough for a Unix socket.

Run `agent-desk open` to open a browser. Use `agent-desk overlay questions` for an agterm action with `AGT_SOCKET`, `AGT_WINDOW_ID` and `AGT_SESSION_ID`. Keep access codes out of command arguments and logs. Sign-in uses a single-use code over the local socket. Processes that run as the same user share a trust boundary. Do not run the service as an administrator.

## Choose where to start threads

In **Sessions**, select **Start dispatcher** and choose a host. To use an existing thread, invoke the `$agent-desk:dispatcher` skill in that thread, then select **Make dispatcher** in the dashboard. To change the host for new assignments, select **Apply to workers** on the dispatcher card. Existing threads keep their current host.

By default, the dispatcher starts a separate worker in the target directory. A pin allows monitoring only. In **Sessions**, open **Dispatcher connection** and select **Pin for monitoring** to pin one session.

To give work to an existing session, tell the dispatcher which session and assignment you mean. Verify the task and IDs. In that session’s **Dispatcher connection**, select the dispatcher, enter the assignment ID and select **Allow once**. This works for pinned sessions too. A successful assignment or transfer consumes the permission and leaves any pin in place.

If work stops, the dispatcher first requests a resume in the same thread. If the worker cannot resume, verify that it has stopped. Open **Assignments** → **Transfer or cancel**, enter the target directory, confirm the stop and select **Start a new worker with the same terms**. This replaces the worker in the same quota slot. Agent Desk cannot stop an external process for you. If the worker reports progress, check the new revision before taking further action.

To pin all open independent sessions, ask the dispatcher to pin them. In **Sessions**, review the dispatcher ID and the list, then select **Pin listed sessions** or **Decline request** within ten minutes. A new request from the same dispatcher replaces the previous one. Agent Desk skips sessions that closed, reconnected or acquired an owner. Sessions opened later stay independent. Select **Dispatcher connection** → **Unpin** to remove a pin without interrupting an assignment.

- **agterm** opens a separate background tab in the window where you opened the dashboard. If you switch windows, you can update the target on the dispatcher card.
- **Codex Desktop** creates a local thread through Codex App Server. The service associates the thread ID with the assignment or role before it sends the first prompt. When you start a dispatcher in a personal profile, the service tries to open the thread through `codex://threads/<id>`. Workers run in the background. **Open session** requests a switch to a specific thread. A successful request does not confirm that the window appeared.
- In a browser, you can use Desktop. In the agterm panel, you can choose either host if the service allows both. A missing terminal address does not imply Desktop.

When the dispatcher needs your decision after checking a result, **Assignments** shows **Awaiting decision**. The worker keeps the same session and slot. Give permissions in the dispatcher chat. For ordinary decisions, use **Questions**. The dispatcher can then send the next agreed step to the same worker or accept the result as final. You can still request cancellation.

The service automatically closes a new agterm worker tab after the dispatcher accepts the result or the worker confirms cancellation. The dispatcher can exit after acceptance. Agent Desk waits for the worker to acknowledge pending notices and finish its turn. It allows up to five minutes after the final revision and checks for four seconds of inactivity. It keeps Codex history and assignment reports.

To keep a worker tab, pin it before acceptance. The service also leaves the tab open if you select it after launch, send a prompt, add a pane, or start other work. It skips existing sessions and uncertain addresses. It requests an undoable close once. Enable undo in agterm settings to restore the running tab during the grace period. With undo disabled, agterm closes it immediately.

Set `AGENT_DESK_LAUNCH=agterm,desktop` to enable both hosts, or specify a single host name. On the first Desktop launch, the adapter runs `codex app-server daemon start` if the default socket is missing. For an isolated profile, set `AGENT_DESK_DESKTOP_SOCKET` to an absolute path and `AGENT_DESK_QUEUE` to the same path with the `unix://` prefix. Agent Desk preserves the user's permission settings. You must still install the plugin and trust its hooks to interact with the agent.

SQLite schema version 2 moves window addresses into routes and keeps existing connections. Before you replace a running service, stop writes and back up the database. A rollback requires the original schema. Save any changes made since the upgrade before you restore the backup.

## Integrations

The local marketplace is in `.agents/plugins/marketplace.json`. For a separate Codex test profile with its own `CODEX_HOME` and the executable on `PATH`, run `codex plugin marketplace add "$PWD"` and `codex plugin add agent-desk@agent-desk-local`. Check the source of the hook commands before you trust them. Both processes must use the same `AGENT_DESK_PROFILE`. Do not enable the same skill or hook from two sources at once.

The command `agent-desk launchd` writes a plist to standard output. It does not install the service. Before registration, check the absolute path to the executable, the environment variables and the profile. By default, the service disables message delivery to Codex and window creation to prevent accidental contact with active threads during import checks.

- Set `AGENT_DESK_QUEUE` to the `unix:///...` address of an isolated app server. Use `local` for the local Codex route. Agent Desk keeps messages until the recipient acknowledges them. A successful queue operation does not confirm that the recipient processed a message.
- Use `AGENT_DESK_LAUNCH=dry` to simulate a launch request. For `AGENT_DESK_LAUNCH=agterm`, set `AGTERM_SOCKET`. In test mode, both `HOME` and `CODEX_HOME` must be inside the test profile. For a personal service, set `AGENT_DESK_PERSONAL=1`, set `HOME` to the user's home directory, set `CODEX_HOME=$HOME/.codex` and set `AGENT_DESK_CWD_ROOT` to the root of the permitted working directories. Use absolute paths in the plist. Personal mode preserves Codex authorization settings and requires the default Agent Desk profile. If the launch result is unclear, check the window manually before you retry.
- Set `AGENT_DESK_VIEW_ONLY=1` to disable user changes and background delivery while you check an imported copy.
- **Send** submits the text in the answer field as a panel answer. **Save draft** is optional. Sending clears a matching draft and keeps a different one. If another window changed the question or draft, compare the versions before retrying.
- Hooks and MCP cannot distinguish queued input from human input by the `user` role alone. For five minutes, Agent Desk can verify a linked turn against an in-memory fingerprint. It does not keep a copy of the chat text for this check. If an option or saved draft matches exactly, review the text and select **Confirm chat answer**. Otherwise, paste the original non-sensitive answer into the separate confirmation field and confirm. A mismatch or expired link sends nothing. **Edit as a panel answer** copies the preview into the answer field for editing. Only explicit confirmation records the chat as the source.
- Use only the designated secure mechanisms for system permissions and secrets. The filter recognizes known formats and can miss other secrets.

## Verification and migration

Run `make check` to check formatting, analyze the code and run the tests. In CI, `make integration` separately builds Agent Desk and starts it in a temporary profile. Two test dispatchers and a worker exchange messages over HTTP and MCP. The test checks that a draft survives a restart, that the recipient acknowledges new terms and that the dispatcher can repeat acceptance. Import tests verify the source database checksums and check that the importer refuses to overwrite data.

To check the installed Codex CLI separately, run `make terminal`. This check uses a temporary profile, a local model simulator and a pseudoterminal. It runs outside standard CI.

To verify a migration, stop writes to the copy or use SQLite to create consistent backups of both databases. With the service stopped and an empty profile selected, run `agent-desk import DIR` with the directory that contains `questions.sqlite3` and `assignments.sqlite3`. Do not copy an open database file without its WAL data. The importer checks references and record counts and rolls back the entire import on error. Keep the old dashboard active if you find any discrepancy, unknown owner or unverified route.

Before switching the live system, obtain separate approval, verify startup in the target terminal, list all active writers and perform a final comparison after stopping writes to both sources. Ensure that the old Rex process cannot write to the old database after the switch. Before the first new write, you can restore the previous entry points. After a write, keep both versions and verify that you can transfer the changes. If you cannot transfer them, restore the new service. Do not overwrite the old databases.

[Plan and status](docs/plans/20261218-agent-desk.md) · [Requirements](docs/specs/agent-desk/spec.md) · [Backend](docs/architecture/2026-12-18-agent-desk-backend.md) · [Frontend](docs/architecture/2026-12-18-agent-desk-frontend.md)

## License

Agent Desk is available under the [MIT License](LICENSE). See [THIRD_PARTY_NOTICES](THIRD_PARTY_NOTICES) for the distribution terms of bundled components.

## Coordinate local work

Open **Resources** with `agent-desk open resources`. Create `tests` with a description and a limit such as 2. All projects that use the same local service share that limit. The dashboard shows holders, elapsed time and queued sessions in order. A lower limit leaves current work running. Delete a resource only when it has no holders or waiters.

In a connected Codex session with `CODEX_THREAD_ID`, choose one of these commands.

```sh
agent-desk run --resource tests -- make test
agent-desk run --resource tests --wait --wait-timeout 30m -- make test
```

The first command returns exit code 75 if busy. Otherwise it forwards the command's output and exit status. The second runs in the background without interactive input. The timeout covers waiting only and defaults to 30 minutes. The CLI returns the job ID, waiter PID, private output and result paths and `notificationEnabled`. This flag reports the configured route. If false, use immediate mode when you need a result in the current turn. A detached job can still run, but it will not wake the session automatically. To cancel a pending request, verify the waiter PID and send SIGTERM to that waiter. A completion notice identifies the job and outcome when the Codex queue is enabled. Keep the paths if delivery is disabled or fails. The files live in a private per-profile directory under `/tmp` and may disappear during system cleanup. Use background mode only for commands whose output is safe to save.

The CLI exchanges admission and completion metadata over private named pipes. It needs no write access to the profile or access to the service socket. Commands keep the caller’s permissions. Update the service and CLI together after current jobs finish.

Limits depend on cooperation. Direct commands bypass them. When the service is unreachable, commands proceed without limits, including pending commands. Reconnection cannot retroactively count those runs. A busy response or missing resource never authorizes a fallback. A separate local supervisor holds an advisory lock until the direct command exits. The command and its descendants do not inherit that lock. Killing the supervisor itself can release the place early.

The plugin provides `list_resources`, `create_resource`, `acquire_resource` and `release_resource`. Agents can create a resource with one place. Only dashboard users can change limits. For multi-step work, keep the manual hold ID and release it after the last action. Questions and idle turns preserve the hold. After five idle minutes or five minutes waiting for a blocking question, the dashboard shows a warning. A session end or a new connection generation invalidates the old hold. The service checks for dead connection processes every 30 seconds. After reconnecting, confirm ownership with a fresh acquisition. See the [resource skill](plugins/agent-desk/skills/resources/SKILL.md).
