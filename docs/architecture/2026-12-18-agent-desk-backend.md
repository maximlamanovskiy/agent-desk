---
title: "Agent Desk · Server and integrations"
type: backend-design
status: draft
updated: 2026-12-18
requirements: ["../specs/agent-desk/spec.md"]
related_design: 2026-12-18-agent-desk-frontend.md
contracts: ["#api"]
---

# Agent Desk · Server and integrations

[Specification](../specs/agent-desk/spec.md) · [Dashboard](2026-12-18-agent-desk-frontend.md)

## 1. Scope

One macOS user manages Codex conversations. The user process `agent-desk serve` runs under launchd, serves the dashboard and owns the SQLite database. Delivery continues when the user closes the dashboard. The AI dispatcher makes decisions through a skill. The terminal creates windows. Agent Desk stores assignments and checks permissions.

One Go executable includes templates, styles, HTMX and local scripts. The application currently needs neither a separate frontend build nor a network broker. Restarting the shared process interrupts all modules. Transactions and idempotent operations preserve changes across failures.

## 2. Modules and ownership

| Module | Data and checks | Operations |
|---|---|---|
| Sessions | Conversation, active connection, connection generation and adapter capabilities | Register, verify the address, launch and close safely |
| Assignments | Roles, permissions, pins, terms and assignment log | Assign, transfer, report, accept and cancel |
| Questions | Topics, draft versions, questions, answers and decisions | Publish, clarify, view history and archive |
| Messaging | Addressed notifications, delivery attempts and acknowledgments | Queue messages, deliver them to the recipient and record acknowledgments |

Each module reads and writes only its own tables and maintains its own migrations. The combined view uses the modules' read operations. For each action, the module stores the change, command result and outgoing record in one short transaction. After commit, a handler forwards the record to Messaging with a stable identifier. Retries are safe after a failure. CLI, terminal and network calls run outside the transaction.

## 3. Data and permissions

- **Conversation.** The agent type and external conversation UUID form the unique key. The connection owns the terminal address, pane, last event time and generation. After a conversation resumes, an older generation cannot disconnect the new one. An ambiguous address disables window controls. Neither the working directory nor the active tab proves ownership.
- **Worker ownership.** Assignments allows one current owner per worker. A one-time association applies to one assignment. Pins are stored separately and allow monitoring only. Assignment and transfer consume the exact dispatcher, worker and assignment grant in the same transaction as the new revision. Only a verified fresh launch can bind without a grant. An explicit user grant specifies the worker, dispatcher and scope. A one-time grant cannot be reused. Each operation checks roles, including when dispatchers compete for a worker.
- **Assignment.** Records include the author, worker, criterion, constraints, terms revision, stage, next report deadline, blocker and links to questions. Each report identifies the terms revision. When the terms change, the previous result remains in history and requires a new review. The service rejects decisions on stale revisions.
- **Question.** Stable topic and question keys are unique per author. Each card preserves message order. Each decision revision references the original answer, author, channel and previous decision. Only the user can see drafts. Drafts have an explicit revision independent of the SQLite rowid.
- **Access.** The user's private directory has mode 0700. The database and local socket have mode 0600. The CLI, hooks and MCP adapter use a Unix socket. The MCP adapter checks `_meta.threadId` against the conversation binding. A UUID in model arguments cannot establish authorship. A malicious process running as the same user remains a threat.

<a id="api"></a>

## 4. Proposed v1 contracts

The dashboard listens on a random port on 127.0.0.1. On startup, the client exchanges a one-time code from the URL fragment for a local session, clears the fragment and receives an HttpOnly cookie with SameSite=Strict. For writes, the service checks Host, session ownership, Origin and CSRF protection. Pages and events require a session. The application bundles all scripts. Keep message text, secrets and access codes out of logs.

### Dashboard

- `GET /v1/view/{section}` returns HTML for sessions, questions, assignments, history or settings. Optional string parameters include sessionId, topicId and cursor. The server validates filters and the cursor. The first page contains up to 50 rows. The server supplies the next cursor.
- `GET /v1/events` sends server-sent events (SSE) with a monotonic id, section name and version. Each event tells the client to reload the view. The client sends Last-Event-ID. The server sends reset if the event history has a gap. The stream excludes answers and draft text.
- `POST /v1/actions/{operation}` accepts form fields and returns an updated HTML fragment. Long operations return 202 and an operation ID for subsequent reads through `GET /v1/operations/{id}`. States are pending, succeeded and failed. A successful write returns 200. If the outcome is unknown, check it again with the same ID.

### Commands and notifications

Each change requires a requestId (UUID). Changes to an existing object also require expectedRevision (a nonnegative integer). An identical retry from the same actor returns the same result. Reusing the key with different data causes a conflict. Object IDs are nonempty strings. Timestamps use RFC 3339 with a time zone. Omit unused optional fields. An empty value cannot clear data without an explicit operation. The names below are logical names. Available operations depend on the channel.

| Operations | Input beyond common fields | Result and access |
|---|---|---|
| register, observe, disconnect | agent, threadId, connectionId, generation (integer), event and turnId if available | The trusted adapter receives sessionId and revision. The service ignores stale events |
| startDispatcher, grant, pin, detach | Working directory for launch. For an association, dispatcherId, workerId, mode once or pinned, and assignmentId for a one-time association | User only. Returns a launch operation or association state |
| assign, report, amend, review, cancel | To assign, supply the shared taskId, task, criterion, constraints and either workerId or a new launch. Task creation accepts maxParallel (positive integer). Later operations take assignmentId and a report, amendment, decision or reason, respectively | The dispatcher assigns and accepts work. The worker reports progress. An amendment requires a user instruction. The user or an authorized dispatcher can cancel |
| resume, replace | Both require assignmentId and expectedRevision. Resume takes a note. Replace takes cwd and stopped=yes | The dispatcher requests delivery to the current worker. Only the panel user can confirm that the worker stopped and reserve a fresh launch at that revision |
| publish, draft, answer, clarify, resolve, archive, restore | To publish, supply topicKey, questionKey, text and impact. Answers take questionId and either text or a reference to confirmed input. Decisions take messageId, decision and limitations. Archiving takes topicId | Agents manage their own questions. The user can draft, answer directly and archive. Returns an ID and revision |
| pending, acknowledge | Optional cursor for reads. Supply messageId to acknowledge | Recipient only. Reads return messages and the next cursor. Acknowledgment changes delivery status |
| previewCleanup, cleanup | Category and cutoff time, then the preview ID | The user receives a list and data volume or the number of deleted records. Any change to the set requires a new preview |

Limit input to 256 KiB and each text field to 64 KiB. Validate before writing. Dashboard errors include a safe explanation, code and request ID. MCP and CLI use the same codes. The mappings are 400 invalid_request, 401 unauthenticated, 403 forbidden, 404 not_found, 409 stale_revision or duplicate_key, 422 invalid_transition and 503 unavailable. Older clients ignore additional optional fields. Breaking changes require a new version. During migration, the MCP adapter retains existing tool names and translates them into v1 commands.

## 5. Behavior and recovery

### Delivery to Codex

Messaging stores the messageId and target conversation. The adapter sends only a marker and an ID through `codex queue --thread <uuid> --message <notification>`. It adds `--resume` when authorized to resume an inactive conversation. Command status cannot confirm that the recipient read the message. The recipient reads its messages through MCP and acknowledges each specific ID. A retry after acknowledgment cannot trigger duplicate execution. The recipient also checks for unprocessed messages on its next startup.

Initially, allow up to three attempts with a 10-second timeout. After confirmed failures, wait 2 seconds before the second attempt and 10 seconds before the third. If the outcome is unknown, check the state first. When attempts run out, show the reason and offer a manual retry with the same messageId. Avoid duplicate delivery through peer-chat. Recover unfinished deliveries after restart. Deferred delivery lets independent work continue.

### Control

Assign an operationId before calling the terminal to create a window. If the outcome is unclear, check whether the window already exists. Disable automatic retries and closure until the binding is certain. The shared taskId owns the concurrency limit. Check and reserve a slot atomically for each assignment. Review and rework occupy the slot until acceptance, confirmed cancellation or confirmed launch failure. Without an explicit limit, the task has no overall cap.

A resume request preserves the stage and targets the current worker through the notification queue. A subsequent report disables replacement. After the user confirms a stop, one transaction removes the old worker from the current revision and reserves a new launch through the dispatcher’s route. The previous connected launch keeps its thread and operation ID. Its assignment link moves to the new launch. The assignment stays active throughout, so the quota count is unchanged. If reservation fails, the transaction rolls back. The panel cannot terminate a worker process.

For requirement 3.5, the dispatcher can record `review_assignment(decision=awaiting_decision)` with a note after checking a report. The existing active snapshot keeps the slot and worker across restarts without a schema change. Clear the report deadline and question link. Send no wake-up while waiting. Reject reports, amendments, transfers and recovery. The dispatcher can accept the current result or call `continue_assignment` after the user approves changed terms. Cancellation follows the usual confirmation path.

Continuation requires the current revision, assignment ID, task, constraints, criterion and decision note. Commit the new terms version, working snapshot and one worker notice together. The command journal deduplicates retries. Transport can redeliver the notice, so workers check history before acting. No operation verifies chat consent or grants permissions. Deploy the service and dispatcher skill together. Before rollback, finish waiting assignments because older versions cannot interpret the stage. Test restart and notice replay through MCP, the panel and a simulated terminal.

An assignment moves from ready for delivery → delivered after acknowledgment → in progress → in review → accepted. Returning work with a reason reopens it. Deadlines and blockers do not change the stage. Record a user amendment together with a notification to the dispatcher. Reports remain available after disconnection. For a transfer on manual disconnection under Q5, obtain confirmation from the replacement before changing ownership atomically. Under Q1 and Q8, close a window only with proof of ownership of the created window and confirmation that no new work has started. If uncertain, keep the window open and show the reason.

### Answers

While questions are open, the adapter temporarily associates ordinary input with a conversation and turn. Exclude protected requests before storage. Do not copy the full conversation. The model proposes a link by turn ID. The server checks the owner, source, card revision and original text. Service notifications can never count as answers. If the source is uncertain, the temporary record is missing or the text could disclose a secret, do not store the original text automatically. For ordinary decisions, the user can confirm in the dashboard. This fallback applies until input provenance can be verified.

A follow-up question leaves the original question open. Store different answers with the channel and time. An explicit correction creates a new revision. If a conflict is ambiguous, reopen the card and pause dependent actions. Preserve drafts from other windows.

## 6. Migration and verification

The original tools in `~/.agents` included the questions dashboard, assignment log, MCP server and worker launcher. The project plugin supplies the agent-questions and dispatcher skills, hooks and MCP. The doctor command checks version compatibility and adapter capabilities. Terminal integrations display and manage windows. Agent integrations handle conversation addresses and events. The first release targets agterm for verification. Keep the existing Rex route until its replacement passes verification.

First import consistent copies of questions.sqlite3 and assignments.sqlite3 into a separate database. Preserve identifiers, message order, original owners, acknowledgments, decisions, limitations, drafts, archive, deadlines and report revisions. For legacy blocked or question states, store the reason separately from the stage. Never guess a missing owner. Report unmatched records. Any discrepancy in references, values or counts blocks migration.

During cutover, disable writes from old clients, verify the final snapshot and repeat the import before switching the shortcut and plugin. Prevent simultaneous writes by the old and new adapters. Before the first new write, the old entry points can be restored. After a new write, first stop changes and preserve the new database. Roll back only after verifying that all differences transferred without loss. If the data is incompatible, restore the new service version. Keep the old files.

Q3 and Q7 propose limiting automatic cleanup to technical events. Before manual deletion, recheck protected links within the transaction. Report data volume separately from file size. Compact the database separately when enough space is available and no writes are active.

### Experiment limits

The experiment used Codex CLI 0.179.0, isolated HOME and CODEX_HOME directories, a local HTTP stub for Responses and a temporary app-server on a Unix socket. An initial exec, queue with resume, another queue during a response and exec resume produced four consecutive inputs in one conversation. The test handler logged SessionStart, UserPromptSubmit, Stop and SessionEnd for the two exec runs. It logged none of these events for the two queue messages. All four messages had the user role. These findings apply only to this setup. Verify the source of real TUI input before enabling automatic answer matching. Verify MCP acknowledgment in the terminal and recovery after failure before retiring the previous delivery mechanism.

## Bulk pins for independent sessions

For requirements 2.2 and 2.3, a connected dispatcher can call `list_independent_sessions` for a paged list of thread IDs and a digest of the complete set and connection generations. `request_independent_pins` takes this snapshot and a fresh batch ID. A changed set requires another preview. MCP identifies the dispatcher from thread metadata. It cannot grant consent. Chat text and agent arguments do not authenticate a panel user.

The assignments module stores one pending batch per dispatcher in an additive SQLite table. Each candidate has a connection generation. A new request replaces the previous batch. A pin or assignment invalidates that candidate even if ownership ends before confirmation. In Sessions, the user reviews the dispatcher and IDs and can decline or pin the listed sessions within ten minutes. The decision consumes the server-generated batch reference and writes ordinary pins in one transaction. Recheck connection generations and roles, skip unavailable candidates and preserve all current work. Request replay uses the existing command journal.

Ship the service and skill together. Older binaries ignore pending rows and understand completed pins. Verify with temporary SQLite databases, the panel and MCP boundary tests. No live migration or deployment is part of this change.

## Worker tab lifecycle (Q1, Q8)

Only a successful new agterm worker launch records a one-use close candidate. The service joins it to the current assignment and original connection. The terminal revision makes it eligible without a dispatcher process or another model decision. An explicit pin or grant retires the candidate. Keep ordinary input as a permanent veto. Classify the startup prompt and exact notices at the hook boundary and verify notice ownership in the service.

After delivery and a quiet idle interval, check the original window, tab, pane and Codex command. Sessions matches the saved route to a host that implements `TabCloser`. Direct hosts and unsupported routes cannot close tabs. After both tree reads, one conditional SQLite delete rechecks eligibility and consumes the exact candidate. Only the caller that deletes the row can request a close. No database transaction or service lock spans either terminal command. Input or a pin that commits after the delete can still race with the terminal command. A crash or uncertain reply can leave a tab open. Never retry a close after undo. The terminal cannot atomically compare all input and pane state during a local close. agterm 0.48.0 rejects `--expect-companions` with `--undoable`. Read the window tree again immediately before the close and reject selection, extra surfaces or companions. Test with isolated SQLite profiles and a substituted terminal. Older binaries ignore the additive table. No backfill or history deletion is required.

Save the pane ID and selection timestamp from the first tree after launch. A newly created background tab can omit the timestamp in agterm 0.48.0. In that case require the same omission on both checks. A selection change protects an unsent draft. The tree cannot identify injected text that bypasses selection and prompt submission, or detached jobs outside Agent Desk.

For a local acceptance check, use a separate test profile and agterm window with undo enabled. Have a dispatcher launch a synthetic worker. Leave its tab in the background. Accept the report and exit the dispatcher. Verify that only the worker tab closes after the final notice and Stop event. Undo the close and check that the tab stays open after a service restart. Repeat with a pinned worker and verify that it stays open.

## Named resources (S1–S5)

The resources module owns additive SQLite tables for the catalog and ordered claims. Create them transactionally on opening schema 2. Existing profiles keep their data. One service serializes admission, reconciliation and edits. The dashboard alone can edit capacity or delete an empty resource. The plugin derives the actor from thread metadata. Manual claims follow the connection generation and expire after loss of liveness. Stop keeps them alive. A separate local supervisor holds a private advisory lock while it waits for the direct command. The service records the job and owner so that completion can reach a disconnected thread. If the service could not register the job, it checks the job ID, owner and outcome in the private result file. It removes abandoned registrations after a day when no claim remains. Each limit edit or deletion checks the dashboard revision. Catalog pages contain up to 50 resources. Reconcile before admission and on dashboard reads, including after restart. Waiting clients retry the same claim in FIFO order. Only the local client executes, including once on transport outage. No command payload crosses the socket. Completion uses the existing notice route with an opaque job identifier and outcome.

Use an isolated profile before rollout. Drain claims before reverting to an older binary which ignores these tables. Preserve the profile and private results. Never restore an older snapshot over later writes.

### Sandbox and process lifetime

Keep the command in the caller's sandbox. A private per-user, per-profile directory under the system temporary directory holds the job locks, output, results and named pipes. The service reads bounded atomic requests from a single pipe. A random reply pipe belongs to one request. Accept only runner admission, completion and notification capability checks. Keep configuration and manual operations on the existing dashboard and MCP routes. Missing service readers permit uncoordinated work. Permission errors must reach the caller. A background receipt reports whether the service has a notification route. Drain old jobs before updating the service and CLI together.

Check process state as well as PID and birth time. An exited process awaiting collection has lost its lease. The foreground supervisor remains alive through a terminal hangup until its direct child exits and uses the child's actual exit status. A pending blocking question can start the idle warning interval even without Stop.
