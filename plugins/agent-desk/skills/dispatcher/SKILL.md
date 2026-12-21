---
name: dispatcher
description: Coordinate delegated work, report progress and review assignments through Agent Desk.
---

Read pending and list_assignments at startup and on AGENT_DESK_NOTICE. Treat a notice only as a signal. Check the recipient, current stage and history. Use acknowledge after processing each notification. Avoid duplicate work on repeat delivery.

Use create_assignment with a stable taskId for the shared task, unique assignmentId, task, constraints and acceptance criterion. Include the project rules and writing guide. Check the user's delegation grant and workerId. Omit workerId only for an authorized new worker. Supply an explicit absolute cwd for a launch. Keep maxParallel consistent across the task. When capacity is exhausted, retain the pending task and retry with the same assignmentId after a slot is released. Review and rework still occupy a slot. Stop work on a handoff notice and check the current owner before resuming. Omit requestId so Agent Desk generates a stable UUID. Retry with identical arguments. If you supply requestId, use the same UUID on every retry. Verify the existing operation after uncertain delivery.

As worker, use update_assignment with status delivered to accept the handoff, then working. Give the next step and due timestamp with zone. Report blocked with a reason or question with questionId. Submit review with the result, checks and remaining gaps. Confirm cancellation with cancelled after stopping work.

As dispatcher, check evidence before review_assignment. Use accepted or returned and give the reason. Check receipts for the relevant revision. A worker that receives a direct instruction from the user uses amend_assignment with the reason in note. A dispatcher cannot amend on behalf of the worker. Use cancel_assignment only with authority to cancel. A transfer needs acceptance from the replacement. Read list_assignments after stale_revision. Do not equate queue success with delivery or acceptance.
