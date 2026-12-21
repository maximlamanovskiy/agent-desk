# Agent Desk · From the existing dashboard to session management

## Goal

With Ctrl+A → Q, the user can see questions from independent and managed conversations, answer in the dashboard or chat and check assignment progress. Assignments, answers and history survive a restart.

## Scope and decisions

**Review mode:** final

[Requirements](../specs/agent-desk/spec.md) · [Server](../architecture/2026-12-18-agent-desk-backend.md) · [Dashboard](../architecture/2026-12-18-agent-desk-frontend.md)

Target macOS, Codex and agterm. Preserve the working Rex route. Use one Go process, SQLite, embedded templates and HTMX, and separate adapters. The project plugin supplies skills and MCP. Other agents, terminal emulation, automatic publishing and migration of the morning briefing are outside the scope.

This draft plan requires a user decision before implementation. The proposed options for approval with this plan are Q1, Q3, Q5–Q11 and M1–M3 from the specification. Use a separate profile, temporary storage and fictional messages for tests. This document grants no permission to install tools or dependencies beyond the agreed scope, switch the personal environment or delete real data.

## Stages

### Task 1. Diagnose connections and delivery to a specific recipient

**Depends on:** none

**Sources:** 1.1, 1.5, 2.4, 4.2, 4.4, 6.1–6.3. Server §§ 4–6.

- [x] **Outcome.** The user can run doctor to check versions and capabilities of Codex, hooks, MCP, agterm and the current Rex route. The command distinguishes queuing, resumption and recipient acknowledgment without reading work messages.

**Verification.** Use a separate profile and two test conversations. Compare direct TUI input, a service message queued during an active turn, resumption, an unreachable address and a retry. Check conversation identity, the original turn, available source indicators and acknowledgment through a test MCP tool. The local stub experiment in § 6 already establishes input order. This task requires terminal verification. If the sources are indistinguishable, keep automatic acceptance of chat answers off. Record capabilities by version.

### Task 2. View existing history in a separate dashboard

**Depends on:** none

**Sources:** 4.1–4.4, 5.2, 6.1. Server §§ 1–4, 6. Dashboard §§ 2–5.

- [x] **Outcome.** A standalone view of imported copies of questions, assignments and archives runs in the browser and agterm. It uses one Go executable and a separate database. The user receives a report on losses and unmatched references. Existing shortcuts and source databases remain unchanged.

**Verification.** Use fixtures from both legacy schemas to check repeated imports, ownership conflicts and preservation of revisions, order, drafts, deadlines and links. With separate permission, compare copies of real databases without displaying text. Verify that access fails without a session and with a foreign Origin. Compare history, filters, overdue indicators and navigation between sections.

### Task 3. Conversation tree and durable notifications

**Depends on:** Task 1 (adapter capabilities), Task 2 (local dashboard and storage)

**Sources:** 1.1–1.5, 2.4, 6.1–6.3. Server §§ 2–5. Dashboard §§ 3–5.

- [ ] **Outcome.** In the test profile, the plugin from the catalog connects Codex to the process running under launchd. Independent conversations appear in the tree. Moving to another window preserves identity. Notifications arrive through queue. The recipient reads and acknowledges them through MCP. Status remains available after a failure.

**Verification.** Test an old connection generation after a move, a repeated command, an incorrect recipient, failure between commit and delivery, and the warning on resume. Reproduce the retry limit in § 5 and recovery without duplicate processing. Use a test double to verify that the adapter can be replaced. Open the dashboard after a restart and check the tree and SSE state.

### Task 4. Shared question queue and answers through two channels

**Depends on:** Task 3 (conversations, notifications and plugin connection)

**Sources:** 1.2, 4.1–4.4, 5.2, 6.2. Server §§ 3–5. Dashboard §§ 3–7.

- [ ] **Outcome.** The skill publishes questions with or without a dispatcher. Users can set priorities, edit options, save drafts, clarify questions and archive topics. Each card has one history with original answers from both channels, their sources and decision revisions. When the source is verified, the service processes a chat answer without requiring reentry. Otherwise, the dashboard explains why confirmation is necessary.

**Verification.** Check a changed decision, a conflict, two open questions, drafts in two windows, repeated delivery and a late SSE event. Simulate protected input without real secrets. Verify that the database, logs and dashboard contain none of this input. Check viewing, restoring and archiving without losing the decision. Confirmation mode alone does not satisfy 4.2 in full.

### Task 5. Manage workers and accept results

**Depends on:** Task 4 (assignment discussions and decisions)

**Sources:** 1.3–1.6, 2.1–2.5, 3.1–3.5, 6.2, Q1, Q5, Q6, Q8, Q10, Q11. Server §§ 3–5. Dashboard §§ 3, 6.

- [ ] **Outcome.** The user starts a dispatcher with the dispatcher skill. The dispatcher creates workers, connects existing sessions at the user's explicit request, receives reports and returns or accepts work. A one-time assignment differs from a pin. A direct user instruction changes the terms and triggers a notification to the dispatcher.

**Verification.** Check competing assignments by two dispatchers, prevention of nesting, rejection without a direct request and rejection of a reused one-time grant. In both rejection cases, a free session stays independent. With three launches for one task and a limit of two, the third waits for acceptance or confirmed cancellation. Review and rework occupy a slot. With no limit, all three can start. Reproduce loss of connection, terms changing before acceptance, rework, transfer, cancellation and pinning. Verify that a window with new user work stays open. If a launch outcome is uncertain, do not create a second window.

### Task 6. Manage retention

**Depends on:** Task 2 (import and storage)

**Sources:** 5.1–5.4, Q3, Q7, Q9. Server § 6. Dashboard § 6.

- [x] **Outcome.** The user can preview, cancel and perform one-time cleanup of old technical events. Scheduled cleanup requires explicit activation. Archiving preserves history. The service shows file size separately from data volume.

**Verification.** Use only a temporary database. Compare the selected set before and after a change between preview and confirmation. Check the retention cutoff, open cards, archive, active assignment, unacknowledged messages, draft revisions and preservation of links after compaction.

### Task 7. Migrate without data loss and verify rollback

**Depends on:** Task 5 (full management cycle), Task 6 (data protection)

**Sources:** 1–6. Server § 6. Dashboard § 7.

- [ ] **Outcome.** A repeatable migration covers the plugin, launchd, shortcuts and storage. Rehearse in a separate profile first. A live cutover requires separate authorization and must stay within its scope. The new Codex route avoids parallel delivery through peer-chat. Keep the old Rex route available until its replacement passes verification.

**Verification.** In rehearsal, stop legacy writes, include the latest changes in the import, check references and confirm there is no second writer. Test rollback before the first write and incompatible new data after a write. Stop the cutover on any discrepancy. After an authorized migration, test the real Ctrl+A → Q shortcut, the separate Assignments entry point, answers and acknowledgment in a test conversation. Without authorization, record only rehearsal results.

## Final verification

At each stage boundary, the worker checks the module's rules and saves results. Task 1 distinguishes delivery states. Task 2 maps old data to the new schema. Task 3 covers generation changes and redelivery. Task 4 covers answer and draft revisions. Task 5 checks permissions and assignment transitions. Task 6 checks protected records. Task 7 verifies the conditions for authorizing and stopping migration.

Run the Task 1 TUI experiment and verify the Task 2 import with fictional data before dependent work. Run the remaining checks from the task descriptions with real processes, databases and UI once on a common version. Rehearse Task 7 before live cutover. Repeat affected checks if a component version changes. Until final review, a completed stage awaits integrated verification. Server timeouts bound external operations. Use a separately agreed reporting deadline for model turns, independent of the transport timeout. Record incomplete scenarios when a dependency is unavailable.

- [ ] Tasks 1–5. On one version, run an end-to-end scenario with two dispatchers and one independent session. A chat answer changes a condition, the dispatcher receives it after reconnection and accepts the result once. Verify the input source and absence of duplicates.
- [ ] Tasks 2, 6, 7. On the same version, check migration results, recovery and data protection. Report the limits of agterm and Rex verification separately.
- [ ] Independently verify acceptance scenarios and review code for all stages on one integrated version. Until then, checked stage outcomes indicate readiness for verification.

## Implementation status · December 18, 2026

The original directory contained only documents and had no Git repository. This project contains the implementation and build. Verification used macOS, Go 1.27.5, Codex CLI 0.179.0 and agterm 0.47.2. No live data migration took place.

| Stage | Result | Verification limits |
|---|---|---|
| 1 | doctor, recipient tests and a separate terminal with a local model. The busy recipient's threadId matched in the test MCP tool. Repeating queue with resume delivered two inputs. The service rejected an unknown address | The test depends on the CLI trust prompt. One retry stopped before launch and the next passed. Direct and service input produced identical hook fields |
| 2 | One Go executable, imports from both schemas and checks of references, owners and counts. Dashboard tested in Chrome and agterm | Synthetic records only. Comparing copies of live data remains a separate operation |
| 3 | Plugin installed in a separate CODEX_HOME. Service started under temporary launchd configuration. Dashboard loaded in agterm. Implemented reconnection, acknowledgments and reconciliation of uncertain launches | Components tested separately. The complete workflow with the active plugin and a real worker still awaits acceptance |
| 4 | Queue, drafts, clarifications and history work. Confirmation of matching text verified through Desk.Call | **Partial.** Chat answers require dashboard confirmation. UserPromptSubmit alone cannot prove authorship. Requirement 4.2 remains open |
| 5 | A separate profile passed a scenario with two dispatchers, a one-time assignment, a criterion change, a receipt, repeated acceptance and a restart | Window creation was simulated. Automatic closure stays disabled without confirmation that no new work has started. The dispatcher follows instructions to retry a deferred launch when a slot opens |
| 6 | Preview, rechecking the selected set, one-time and scheduled event cleanup. Verified that a draft and an unacknowledged answer survived test database compaction | The user sets the automatic retention period. The dashboard estimates event volume from content |
| 7 | Rehearsed import, a final amendment and refusal to overwrite a nonempty profile. Legacy sources remained unchanged | Shortcut migration, live Rex routes, reverse migration of incompatible records and live migration still await acceptance |

Checks included `make check`, `go mod verify`, data transfer and an end-to-end restart scenario. A separate Chrome instance passed sign-in, option selection, save, submission and page refresh. Independent checks found issues with filtering, recipients, import, reconnection, pagination and recovery. The team retested affected paths after fixes. Full acceptance remains open until the outstanding scenarios pass.

The next check is to launch a real worker from agents in the test profile, receive an addressed notification and acknowledge it through the installed plugin. Until then, keep the current mechanism active and leave live conversations on the existing database.
