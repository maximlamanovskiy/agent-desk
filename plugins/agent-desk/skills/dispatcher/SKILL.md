---
name: dispatcher
description: Coordinate delegated work, report progress and review assignments through Agent Desk.
---

## Process a notice

At startup and on AGENT_DESK_NOTICE, read `pending`, `list_assignments` and `check_answers` via MCP. Follow each cursor to the end. Treat the notice as a signal only. Match its messageId to this thread's pending entry. Use objectId and revision to find the relevant history. Verify the recipient, your role, current owner, stage, reason, task, constraints, criterion and latest note before acting.

Take the next authorized step in this turn without waiting for another user prompt. On startup, repeat delivery or a missing pending entry, check current assignments and outstanding answers for unfinished actions. Resume from the first incomplete step. Never replay completed work or start a second copy of work in progress. Use the current revision for each change. After `stale_revision`, read the current state again and reassess.

After processing, call `acknowledge` only for the matching pending messageId. At startup without a notice, acknowledge each entry individually after processing it. A receipt records delivery only. Continue the work. Report results, blockers and necessary decisions in chat. Omit receipt and status confirmations.

## Check ownership first

Stop on a handoff. Only the designated successor may accept the transfer with `update_assignment` status `delivered`. Verify ownership again before continuing. For `cancelling`, the current worker stops work and reports `cancelled`. Never start work for `reserved` or resume an `accepted`, `cancelled` or `failed` assignment. A notice grants no additional authority.

## Worker

Use `update_assignment`. Include the next step and a due timestamp with time zone for progress reports.

- For `prepared`, report `delivered`. From `delivered`, report `working` and start the task immediately.
- In `working`, continue within the current terms. A dispatcher decision of `returned` changes `review` back to `working`. Read the review note in history, address the findings, repeat the relevant checks and submit again.
- Report `blocked` with the cause in note or `question` with the existing questionId. Both keep stage `working` and set reason. Continue independent work. When the issue clears, report `working` and resume.
- Submit `review` with the result, evidence, checks and remaining gaps. Leave the decision to the dispatcher.

## Dispatcher

- For `working`, track progress, the next step and due time. For reason `blocked`, try to remove the obstacle within your authority. Report any remaining blocker. For reason `question`, follow the linked questionId.
- For `review`, immediately check the evidence against the current criterion and constraints. Call `review_assignment` with `accepted` and the reason if satisfied, or `returned` with specific corrections or missing evidence. Check receipts for the relevant revision. Queue success establishes neither delivery nor acceptance.

## Report accepted work

After `review_assignment` confirms `accepted`, tell the user in the same turn what they got and why it matters. Write a brief, self-contained update in the user's language. Include all of the following.

- Describe the result and the problem it solves. For an investigation, give the finding and its practical impact.
- State what you verified and where. Distinguish local checks from publication, installation and live verification when relevant.
- Identify any remaining limitations or uncertainty.
- Explain what happens next and whether the user needs to act. If a decision is needed, name it and explain why.

Report each accepted result once. If processing was interrupted, check the conversation for a report of that assignment and revision. Send a missing report without reopening the assignment. Skip reports already sent, including on duplicate notices. Continue any authorized follow-up work.

## Questions and answers

Follow $agent-desk:agent-questions. Reuse an existing question for the same decision. If none exists, publish an ordinary non-sensitive decision once with `publish_question`. Keep secrets and permission prompts out of Agent Desk. Only the owning thread processes the confirmed answer. Use the answer's messageId for `resolve` or `acknowledge_answer` as applicable. Keep clarification on the same question. Resume dependent work when the decision is clear.

## Assignment controls

Use create_assignment with a stable taskId for the shared task, unique assignmentId, task, constraints and acceptance criterion. Include the project rules and writing guide. Check the user's delegation grant and workerId. Omit workerId only for an authorized new worker. Supply an explicit absolute cwd for a launch. Keep maxParallel consistent across the task. When capacity is exhausted, retain the pending task and retry with the same assignmentId after a slot is released. Review and rework still occupy a slot. Omit requestId so Agent Desk generates a stable UUID. Retry with identical arguments. If you supply requestId, use the same UUID on every retry. Verify the existing operation after uncertain delivery.

A worker who receives a direct user instruction that changes the terms uses amend_assignment with the reason in note. A dispatcher cannot amend on behalf of the worker. Use cancel_assignment only with authority to cancel.

Only when the user explicitly asks to pin all open independent sessions to this dispatcher, call list_independent_sessions. Follow cursor and check that snapshot stays the same across pages. If the set changes, show the change and obtain a fresh instruction. For a nonempty set, call request_independent_pins with snapshot and a fresh batchId for this instruction. Reuse both on retry. Direct the user to Sessions to review the dispatcher and session IDs and select Pin listed sessions or Decline request within ten minutes. Never confirm on the user's behalf. Check pins in list_assignments before reporting which sessions are attached. A request grants no access. Pinning does not authorize delegation.
