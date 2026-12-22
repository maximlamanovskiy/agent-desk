# Agent Desk · Session coordination

**Discussion draft · 18 December 2026** [Panel](prototype.html) · [Requirements matrix](requirements-matrix.md)

The user runs several conversations at once and can see which ones need attention. A session is a conversation with an agent. A connection links that conversation to the current agent instance and terminal window. The terminal displays the conversation. An assignment links a dispatcher to a worker for the duration of the work. Pinning keeps that link between assignments.

This specification draws on the Agent Desk discussion of 18 December. Sections 1–3 cover comments 1–9 and 12 and the decision on direct instructions. Section 4 covers comments 10–11 and the agreement on shared history. Section 5 describes the proposed cleanup procedure that the user requested. Section 6 reflects the decision to make Agent Desk a standalone project with a plugin marketplace. The examples on screen are fictional.

## Functional requirements

<a id="group-1"></a>

**1. Sessions**

<a id="c1-1"></a>

**1.1.** When the user starts or resumes a conversation with a connected agent, a session automatically appears in the tree. Reconnecting the same conversation updates its row and preserves assignments and questions, even if the user switches terminals.

<a id="c1-2"></a>

**1.2.** The user works directly with an independent session. Its questions remain available without a dispatcher.

<a id="c1-3"></a>

**1.3.** The user can start several independent dispatchers. Each runs as an AI agent with the dispatcher skill.

<a id="c1-4"></a>

**1.4.** Each dispatcher heads a group in the tree. Its workers appear below it. Independent sessions appear in a separate group.

<a id="c1-5"></a>

**1.5.** The panel uses integration events to determine session status. For example, a dispatcher’s row can show “Disconnected” while a worker’s result awaits review.

<a id="c1-6"></a>

**1.6.** A dispatcher cannot create or appoint another dispatcher.

<a id="group-2"></a>

**2. Delegation**

<a id="c2-1"></a>

**2.1.** A dispatcher can start a new worker within the scope of the task and the permissions the user granted. No quota applies by default. If the user limits the number of workers for a task, the dispatcher defers additional launches. A slot stays occupied from launch reservation until acceptance, confirmed cancellation or confirmed launch failure. Review and rework keep the slot occupied.

<a id="c2-2"></a>

**2.2.** By default, the dispatcher starts a separate worker in the target directory. To assign or transfer work to any existing session, the user must explicitly request it and grant permission in the panel for that dispatcher, worker and assignment ID. The first successful assignment or transfer consumes the grant. Agents cannot issue grants.

If work is interrupted, the dispatcher first requests a resume in the same session. If the worker cannot resume, the user can confirm that it stopped and launch a fresh replacement. The replacement keeps the assignment ID, current terms, history and quota slot. The previous worker loses authority when the replacement is reserved. A new report invalidates a pending replacement request.

<a id="c2-3"></a>

**2.3.** After acceptance or cancellation of a one-time assignment, a previously independent session becomes independent again. Single and bulk pins permit monitoring only. If the user pins the session to a dispatcher, the link persists between assignments until the user unpins it. Unpinning leaves the current assignment in progress. Losing the terminal connection preserves the pin.

<a id="c2-4"></a>

**2.4.** Agent Desk addresses each message to a specific conversation. The sender sees “Received” only after that conversation acknowledges receipt.

<a id="c2-5"></a>

**2.5.** If someone tries to assign a second dispatcher, Agent Desk rejects the request and identifies the current dispatcher.

<a id="group-3"></a>

**3. Assignments**

<a id="c3-1"></a>

**3.1.** The dispatcher specifies the task, constraints and acceptance criterion. The assignment stage is “Ready for delivery” until the worker acknowledges receipt. It then changes to “Delivered”.

<a id="c3-2"></a>

**3.2.** When the user changes the task directly, the worker updates the assignment terms and notifies the dispatcher. The dispatcher reviews the result against the latest terms. A request for a progress update leaves the terms unchanged.

<a id="c3-3"></a>

**3.3.** If the dispatcher disconnects, the worker continues within the assignment scope. When the dispatcher reconnects, it can see the result and the latest terms.

<a id="c3-4"></a>

**3.4.** When the worker confirms the start, the assignment moves to “In progress”. The worker reports progress and submits the result for review. The panel shows blockers and pending answers separately from the assignment stage.

<a id="c3-5"></a>

**3.5.** The dispatcher accepts the result under the current terms or returns it for rework with a reason. Agent Desk rejects acceptance based on outdated terms. After checking an intermediate result, the dispatcher can select “Awaiting decision”. The same worker keeps the assignment and its slot without new work or automatic tab closure. After the user decides, the dispatcher can accept the result as final or send the next approved task, constraints and criterion to the same worker. History retains both versions. Cancellation remains available.

<a id="group-4"></a>

**4. Questions and decisions**

<a id="c4-1"></a>

**4.1.** Every ordinary question that requires a user response automatically appears in the shared list. The agent indicates how the question affects work. “Blocking” means work must stop. “Decision needed” means work can continue up to a specific step. “Can wait” means the agent can finish the current work without an answer.

<a id="c4-2"></a>

**4.2.** The user can reply in the agent’s chat or in the panel. Both channels share a single card history. It records the exact reply and its source separately from the agent’s summary of the user’s decision.

<a id="c4-3"></a>

**4.3.** If a reply could apply to several questions, the agent asks for clarification. A follow-up question keeps the card open. After the agent processes an explicit decision, the card moves to history. An explicit change of decision preserves both versions. If replies conflict without an explicit correction, the agent keeps both replies and requests clarification. The question stays open and any dependent action waits for clarification.

<a id="c4-4"></a>

**4.4.** If a reply contains a secret, Agent Desk excludes the reply from history. Secrets and system permission requests stay in secure channels. Agent Desk never copies their contents into cards.

<a id="group-5"></a>

**5. Storage**

<a id="c5-1"></a>

**5.1.** The user can clear accumulated data in Settings.

<a id="c5-2"></a>

**5.2.** History groups cards for the same task into a topic. Once all questions are resolved, the user can move the topic from history to the archive. All its cards remain accessible there.

<a id="c5-3"></a>

**5.3.** Before deletion, the panel shows which data the selection includes.

<a id="c5-4"></a>

**5.4.** Cleanup excludes open questions, drafts, active assignments and messages that still await acknowledgment.

## Nonfunctional requirements

<a id="group-6"></a>

**6. Compatibility**

<a id="c6-1"></a>

**6.1.** Agent Desk runs independently of the terminal.

<a id="c6-2"></a>

**6.2.** The first Codex plugin supplies the question and dispatcher skills through the project’s plugin marketplace.

<a id="c6-3"></a>

**6.3.** A new agent integration can coexist with the Codex integration.

## Acceptance scenarios

| Conditions and action | Expected result | Requirements |
|---|---|---|
| Resume an independent conversation without a dispatcher. The agent asks the user a question. | The tree shows one row. The question appears in the shared list. | 1.1–1.2, 4.1 |
| Start two dispatchers. The first creates a worker. The second tries to take over that worker and start a subordinate dispatcher. | Agent Desk rejects both attempts. The worker stays with the first dispatcher. | 1.3–1.4, 1.6, 2.1, 2.5 |
| At the user’s request, link two sessions and pin one. Accept both results after rework. | Only the pinned session stays with the dispatcher. | 2.3, 3.1, 3.4–3.5 |
| While the dispatcher is offline, the user removes the requirement to commit. | The worker keeps the changes uncommitted and sees receipt as pending until the dispatcher acknowledges it. On return, the dispatcher sees the updated terms and the result. | 1.5, 2.4, 3.2–3.3 |
| With two questions open, type “Why?” in chat. Then select an option on one card. | The clarification leaves both questions open. After processing, history shows one answer and the corresponding decision. The other question stays open. | 4.2–4.3 |
| Send an unambiguous reply in chat while the panel is open. | After processing, the reply shows chat as its source. The user need not reply again in the panel. | 4.2–4.3 |
| The agent requests a password or system permission. | Neither the list nor history contains the request details. | 4.4 |
| Request cleanup with a draft and a received but unacknowledged message present. | Cleanup excludes both items. Both remain available afterward. | 5.1, 5.3–5.4 |
| Enable the Codex plugin from the project marketplace and open the panel outside the terminal. | Both skills and the session list are available. | 6.1–6.2 |
| Try to link an independent session without a user request. | The session remains independent. | 2.2 |
| Cancel a one-time assignment for a previously independent session with no pin. | The session returns to the independent group. | 2.3 |
| Archive a resolved topic. | The archive contains the full topic history. | 5.2 |
| Connect a second agent of a different type. | The Codex conversation still accepts assignments. | 6.3 |
| Resume a conversation in another window. Then receive a close event from the old window. | The new address stays active. No duplicate appears. | 1.1 |
| Set a limit of two workers for a task and request three concurrent launches for it. | The third launch waits for a slot. Without an explicit limit, no quota applies. | 2.1 |
| Ask a nonblocking question while the worker is working. | The stage remains “In progress”. The question appears separately. | 3.4, 4.1 |
| Change the acceptance criterion during review. | Agent Desk rejects acceptance under the old criterion. Both parties see the new terms. | 3.2, 3.5 |
| Select different answers in the two channels. Then explicitly change the choice. | The action waits for clarification. History shows both replies and the final choice. | 4.2–4.3 |

## Decisions to verify in the first release

The architecture discussion on 18 December clarified 1.1, 2.1, 2.3, 3.1–3.5 and 4.3. Requirements 4.3 and 2.1 incorporate Q2 and Q4, respectively. The following proposals inform the plan. They grant no permission to close working conversations or delete data.

- **Q1, Q8.** After acceptance or a confirmed stop following cancellation, close only an unpinned connection that the dispatcher created. Keep the window open if the state is uncertain, the user has started new work or no safe way to close it exists.
- **Q10, Q11.** Allow the user to pin a newly created worker before acceptance. Keep the original conversation address in history after closure. Resumption depends on whether the conversation still exists.
- **Q5.** Before manually disconnecting a busy session, transfer the assignment with acknowledgment from the new worker or cancel it. Keep the original link until confirmation.
- **Q6.** The dispatcher decides only matters within the assignment scope. The user makes decisions beyond the dispatcher’s authority.
- **Q3, Q7, Q9.** Offer manual cleanup of technical events in Settings. Let users opt in to automatic cleanup with an initial retention period of seven days. Preserve decision and result history.

## Interface options to verify

M1 — Ctrl+A → Q opens Questions. M2 — The tree stays accessible in History. M3 — Cleanup preview and confirmation appear on the same screen. The prototype illustrates the proposed interface. It performs no real operations.

## Related documents

[Server and integrations](../../architecture/2026-12-18-agent-desk-backend.md) · [Interface](../../architecture/2026-12-18-agent-desk-frontend.md)
