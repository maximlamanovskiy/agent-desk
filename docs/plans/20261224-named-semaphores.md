# Named semaphores in Agent Desk

## Goal

Two independent sessions in different projects can share one test limit. With a limit of two, a third coordinated command waits or returns busy. The user can see who holds each place and change the limit without interrupting work.

## Agreed scope and decisions

**Review mode:** final

The following IDs refer to the product discussion of 24 December 2026.

- **S1 · Scope.** All projects and working copies on the machine share the same named resources. Within the existing single-user installation, route all participating sessions to the same personal service. Keep test profiles isolated. Separate OS accounts, direct shell commands and concurrency internal to a test runner are outside this mechanism.
- **S2 · Authority.** Users can create resources, set limits and delete unused resources in the dashboard. Agents can list resources and create a missing name with a description and limit one. Creating an existing name returns it unchanged. Only the user can change limits. Decreasing a limit preserves all holders. Nobody can force release. Reject deletion while occupied.
- **S3 · Commands.** Offer immediate admission or a busy result, and background waiting with automatic execution and notification. Running commands retain their places until exit even if the initiating session closes.
- **S4 · Manual use.** A session can hold a resource across actions, questions and turn boundaries. Release on owner request, session end or lease expiry after loss of liveness. Show prolonged inactivity without revoking a live lease.
- **S5 · Outage.** Continue ordinary work without limits when Agent Desk is unavailable. This can temporarily exceed the configured limit. Never use an outage to bypass execution permissions.

Implementation choices proposed here include one shared name `tests`, FIFO ordering per resource and rejection of deletion while requests are queued. Exact names prevent duplicate creation. Agents must check descriptions to avoid synonyms. This is cooperative coordination within the [local trust boundary](../../README.md), with no interception of arbitrary commands.

## Execution prerequisites

Before changing schema or public contracts, record the short design in the [server design](../architecture/2026-12-18-agent-desk-backend.md) and [dashboard design](../architecture/2026-12-18-agent-desk-frontend.md). Cover module ownership, atomic admission, identity, recovery, migration from the current schema, compatibility, isolated rollout and rollback. Keep commands and their permissions in the invoking environment. The service owns coordination and stores only necessary metadata. Validate process and session lifetime assumptions on macOS and Linux before relying on them. This plan authorizes no personal installation or deployment.

## Tasks

### Task 1. Share a resource limit across local commands

**Depends on:** none

**Sources:** S1–S3, S5, [server design §§2–6](../architecture/2026-12-18-agent-desk-backend.md), [web actions](../../internal/web/action.go), [MCP tools](../../internal/codex/tools.go).

- [x] **Result:** The user manages named resources in an English dashboard with Russian translations. Show description, occupancy, limit, holders and elapsed time. Preserve user text. Enforce positive limits and user-only changes at the server boundary. Derive authority from the entry point. Reject agent attempts to supply a limit, delete, impersonate the user or release another owner's place.
- [x] **Result:** Agents can discover and create resources through MCP. Teach the plugin to consult the catalog at session start and before creating a name, reuse `tests` across projects and run tests through the CLI. Document setup and the limits of name matching. Concurrent creation produces one record. Limit edits and admissions serialize against the same state.
- [x] **Result:** A local CLI runner tries once, starts the command only on admission or service outage, and preserves output and exit status. Busy, invalid input and denial never trigger fallback. Use bounded connection attempts. A lost reply cannot start a second copy or leave a permanent reservation. Track the actual command through success, failure, signals, wrapper loss and service restart. Reconcile surviving holders before new grants. Avoid relying on a reusable PID alone. Untracked outage work may overlap later grants. Never replay it.

**Verification:** The implementer checks authorization, repeated creation, admission after a decrease and fallback classification with focused unit tests. Verify dashboard actions in both languages. Defer real process, storage and transport checks to F1 and F2.

### Task 2. Wait for a place without keeping the model active

**Depends on:** Task 1 (shared admission, local runner and catalog).

**Sources:** S1–S3, S5, [Codex notification adapter](../../internal/codex/notify.go), [message delivery](../../internal/messaging/module.go).

- [x] **Result:** A local background runner waits in order, starts once when eligible and reports completion, failure or timeout to the originating thread. Show queue position and owner in the dashboard. A new immediate request cannot bypass earlier waiters. Reevaluate the queue on release and limit changes. Remove cancelled or abandoned waiters. Cancel unstarted work on confirmed session closure. Preserve running work.
- [x] **Result:** Keep the runner as the sole launcher even across disconnects. On service loss a live waiter proceeds locally once without a grant. Invalidate stale queue entries on reconnect. Keep a local result available if notification fails. Use the existing notice and acknowledgment route when available. Repeated delivery cannot repeat execution. Document how agents choose immediate return for independent work or background waiting with no model polling. Keep command arguments, output and credentials out of notices.

**Verification:** The implementer checks queue order, capacity changes, cancellation versus grant and duplicate completion with deterministic unit tests. Defer cross-process wake-up and outage checks to F2 and F3.

### Task 3. Hold a place during multi-step work

**Depends on:** Task 1 (shared admission, ownership and dashboard).

**Sources:** S2, S4, S5, [session transitions](../../internal/sessions/observe.go), [connection probe](../../internal/codex/alive.go), [plugin hooks](../../plugins/agent-desk/hooks/hooks.json).

- [x] **Result:** Agents can acquire a place immediately through MCP, supply a reason and explicitly release their own manual hold. Busy returns control. Count manual and command holders together. Show owner, reason, duration and an idle warning in both languages. Document release duties and how to continue without a hold during an outage.
- [x] **Result:** Renew automatically without model calls while the owning connection lives. Bind ownership to its generation. A question or Stop only marks inactivity. SessionEnd releases promptly even if no command ever ran. Detect crashes without relying on a final hook. Reconcile liveness on service restart. Ignore stale releases and renewals. When coordination returns, verify ownership before continuing and acquire again if it was lost.

**Verification:** The implementer uses a controlled clock to check idle versus expiry, owner checks, stale events, repeated release and mixed occupancy. Verify that neither the dashboard nor agent tools offer forced release. Defer real lifecycle checks to F4.

## Final verification

Use temporary private profiles, synthetic data and harmless local commands. At each Task boundary record focused checks and mark delivered results as implemented pending final review. Run the following integrated checks once against the same revision. Use readiness signals and bounded waits derived from the configured connection, notification and lease intervals. Record those bounds and distinguish simulated delivery from a live wake-up.

- [x] **F1 · Tasks 1–3.** The implementer runs `make check` including the existing 90-second assignment restart check. Verify migration on a populated temporary prior database, preserved records and persistent limits. Exercise the real UI and MCP entry points to confirm only dashboard users can edit limits and no caller can force release.
- [x] **F2 · Tasks 1–2.** The implementer records start and exit events from three runners in separate directories on macOS and Linux. At limit two, observe two starts and a busy third attempt. Queue the third and reduce to one. Let the first command exit and close the second session while its command still runs. Verify the third starts only after the second command exits. Exercise wrapper death with a surviving child, abnormal command exit, service restart and an outage during waiting. Confirm one launch per request and no leaked capacity after recovery.
- [x] **F3 · Task 2.** The implementer uses an isolated Codex route to verify one completion reaches the correct thread, acknowledgment stops redelivery and a disabled route leaves a readable result. Verify cancellation before launch. Report any unavailable live route separately.
- [x] **F4 · Tasks 2–3.** The implementer holds the only place across a question and Stop. Check that a second session sees busy. Restart the service while the owner remains idle and alive. After recovery, queue a command from the second session and verify it stays blocked until explicit release. Repeat with session closure and abrupt owner loss using the actual connection adapter. Confirm the next waiter proceeds and late events cannot release a newer hold.
- [x] **F5 · Tasks 1–3.** Independent reviewers audit acceptance against S1–S5 and review the integrated code and evidence for the same revision. Record gaps and recheck affected behavior after fixes.

## Delivery record · 25 December 2026

All three Tasks passed independent acceptance and code review after repairs. Review base `21986863f6ed809c4f19efe34dfdb150ffc972bf` on master. The reviewed working files, including untracked additions, had aggregate SHA-1 `7497944bc58830c060b26a2756ec80612d0f1c86` before recording these results. No commit, installation or deployment.

- **F1.** `make check` passed on macOS arm64 with zero lint issues. SQLite tests covered a populated schema 2 migration, preserved capacity, repeated creation, permissions, stale form submissions and pagination. HTTP tests covered both languages. Chrome layout checks used rendered fixtures at 390 and 980 pixels.
- **F2.** The binary rehearsals passed on macOS and Linux arm64 with an init process to reap exited children. They exercised separate directories, FIFO admission, a decrease from two to one, session closure, service restart, loss of the outer runner and fallback during an outage. A private supervisor now holds the lock until the direct command exits. Killing that supervisor itself can still release capacity early.
- **F3.** The rehearsals checked local results, cancellation, failure before admission, notification routing and acknowledgment. Temporary Go overlays used the installed Codex CLI, an isolated app server and a simulated model. Both successful and failed commands woke the originating thread. A separate probe verified matching hook and MCP parent processes. A temporary check covered an expired deadline before context cancellation.
- **F4.** Tests covered the idle warning, explicit release, closure, PID reuse before and after the connection check, stale release and restart. A temporary probe killed a real local owner process and verified that the waiting job then acquired its place. The service checks connection identity at startup and every 30 seconds. This is a liveness check, with no expiry for an idle but live connection.
- **F5.** Independent review found issues with descriptor inheritance, stale owners, startup recovery, revisions, notification delivery and cancellation. The final rechecks found no outstanding blockers. Temporary checks also covered pruning abandoned job registrations without deleting active ones. Personal sessions and the installed Agent Desk service were outside verification.

## Review repairs · 25 December 2026

The sandbox review supersedes the earlier CLI transport and verification notes. The reviewed aggregate before this entry was `f71acd34b74ae4e0d1edb57b2abb2daea9e49e84` on the same base.

- **F1–F2.** In a real Codex workspace-write sandbox on macOS, the CLI used private named pipes under `/tmp` with an isolated service profile outside the writable roots. With one holder, the second immediate command returned 75 and a third job waited until release. The job then wrote one output line and reported success. Stopping the service allowed an uncoordinated command. The caller retained its original permissions. Tests also cover a lost pipe reader, a full pipe, caller deadlines and invalid endpoints.
- **F2–F3.** `make check` passed on macOS. The Linux arm64 binary rehearsals passed in a local container with networking disabled. Tests covered terminal hangup, a child handling termination with exit zero, a real exit 17 and disabled delivery. An isolated Codex CLI app server with a simulated model received the completion notice with delivery enabled. The catalog and background receipt now report delivery configuration.
- **F4.** macOS and Linux tests detected an exited child before its status was collected. New blocking questions start the idle warning interval even without Stop. Questions already open before migration lack a publication timestamp and use Stop until a new clarification. Admission now checks the relevant resource and active queue prefix. No throughput benchmark was run.
- **F5.** Independent reviewers rechecked the fixes. No blocking findings remained. The review did not install the new binary or plugin in the personal environment.
