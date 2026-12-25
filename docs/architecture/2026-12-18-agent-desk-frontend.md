---
title: "Agent Desk · Dashboard"
type: frontend-design
status: draft
updated: 2026-12-18
requirements: ["../specs/agent-desk/spec.md"]
related_design: 2026-12-18-agent-desk-backend.md
contracts: ["2026-12-18-agent-desk-backend.md#api"]
---

# Agent Desk · Dashboard

[Requirements](../specs/agent-desk/spec.md) · [Prototype](../specs/agent-desk/prototype.html) · [v1 contracts](2026-12-18-agent-desk-backend.md#api)

## 1. Purpose

The user reviews questions from all agents, opens a specific conversation and checks assignment progress. The [specification](../specs/agent-desk/spec.md) defines the rules. The prototype defines the layout. In the release, events from the worker, user and dispatcher replace simulated actions. Users cannot present their own actions as worker reports.

## 2. Components

Go's html/template renders the page shell and fragments. Bundled HTMX requests the fragments. Plain JavaScript manages the SSE subscription, focus and unsaved input. The build requires neither Node.js nor resources from a CDN. Svelte would require a separate build process. The chosen design requires explicit protection of form state when replacing HTML.

## 3. Navigation

| Section | Contents and actions |
|---|---|
| Sessions | Dispatcher groups and independent conversations. Rows show the name, connection state, pending question count and selected conversation. The right pane shows the task, stage, latest report, deadline and blockers |
| Questions | Shared queue with an optional agent filter. Show blocked work first, then decisions needed before the next step, then deferred answers. Show the oldest questions first in each group | The panel action `dismissQuestion` checks both revisions, closes only the open question and queues a notice for its owner in the same transaction. It retains messages, prior decisions and the saved draft in History. Pending answers stop awaiting processing. A stale request leaves the question unchanged. No schema migration is required.
| Assignments | Worker, criterion and revision, stage, overdue indicator, constraints and history. Restore filters, scroll position and focus when the user returns from a linked question |
| History | Original answer, source, time, decision, limitations and amendments. Separate actions archive and restore topics |
| Settings | Storage size, data volume, technical event retention period, records selected for one-time deletion and confirmation |

Keep the Ctrl+A → Q shortcut for Agent Questions and a separate Assignments command. Normal startup opens the session tree. Users can collapse the tree in narrow windows. Agents continue working when the user switches sections. The browser provides the same interface. The dashboard has no built-in terminal emulator.

## 4. State

The server owns the data. The client keeps selected IDs, filters, expanded topics, scroll position and unsaved text in page memory. Display session state, assignment stage and question priority separately. For example, “In progress” can coexist with “Awaiting answer”. Pair color indicators with text. Support keyboard controls and preserve focus during list updates.

If the SSE connection fails, show the last update time, retain input and offer a retry. Reload changed sections on reconnection. After reset, reload the entire current screen. Compare versions before replacing a node. Use separate messages for an empty queue, no filter matches and a lost connection. If the window address is uncertain, hide window actions and explain why.

## 5. Requests

Read sections through `GET /v1/view/{section}`. For actions, use `POST /v1/actions/{operation}` according to the [server contract](2026-12-18-agent-desk-backend.md#api). For 202, show progress until the operation finishes. Check the result by operationId after a notification or manual refresh. For 409, display the current revision beside local input. Never silently retry a stale choice. For 401, prompt the user to reopen the dashboard. For 403, explain the restriction. For 422, retain field values and identify the error. If the outcome is unknown, retry only with the original requestId.

## 6. Main workflows

1. **Answer.** Choosing an option copies it into an editable field. Mark the recommendation separately. Save the draft with a revision. Enable submission after the server confirms the save. Show “Sent” until processing finishes. Move the card to history after a decision. A clarification leaves it open. If a chat answer arrives while local changes are unsaved, retain the local text and offer to copy it. If the source is unclear, offer confirmation in the dashboard.
2. **Connect.** Show the conversation, dispatcher and task. Default to a one-time association. Pinning requires an explicit choice. Show the current owner on conflict. When the address changes, update the row without reassigning the worker.
3. **Direct instruction.** Identify the old and new terms, author and acknowledgment. Keep the previous result in history pending a report against the current criterion. Show the reason for rework. After acceptance, update the tree according to the association type.
4. **Cleanup.** Leave automatic cleanup under Q3 off by default. A one-time preview shows the period, record count, volume and exclusions. Cancellation leaves everything unchanged. Require another preview if the set changes. After completion, show the deleted data volume and file size separately.

## 7. Compatibility

The existing dashboard in `~/.agents/skills/workflow/agent-questions/web-demo` already protects drafts and supports archiving, agent filtering, deadlines and navigation from assignments to questions. Preserve these features during migration. Resetting the prototype demonstration cannot delete real history. Simulating a status change with a prototype button cannot authorize an assignment stage change. Use the same data in agterm and a browser to verify input in two windows, navigation back to a question and connection loss.

## Panel language

Each profile stores one choice in SQLite because agterm discards overlay cookies when the panel closes. The browser and agterm share this preference. An empty profile uses English. Authentication cookies keep their existing lifetime.

The authenticated action `POST /v1/actions/setLanguage` accepts a request ID and a language code (`en` or `ru`). The service commits the choice before notifying open panels. The shell and fragments read the same preference. A panel reloads when the response language changes, subject to the existing guard for unsaved edits. A failed save keeps the current page open.

Startup creates the optional single-row table on existing profiles. Earlier binaries ignore it. Verify the default, both switches, a fresh session after restart and rejection of unsupported codes.

## Resources (S1–S5)

Use the authenticated dashboard and existing form protections. List capacity, occupancy, elapsed time, owners, idle warnings and ordered waiters. Users create, change capacity and delete empty resources. Reductions preserve holders. Reject stale deletion of occupied resources on the server. Provide no eviction action. Keep labels bilingual and preserve descriptions and reasons verbatim.
