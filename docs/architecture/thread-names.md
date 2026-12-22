# Thread names in the panel

Codex owns thread titles. Agent Desk keeps routing, ownership and history keyed by thread ID. The panel resolves references on each page, including offline authors. It prefers a Codex title or agent nickname, then the launch name, then the project directory and the last eight characters of the ID. The suffix distinguishes threads created close together. The session details expose the full ID for copying.

Use the existing Codex App Server connection in a validated profile. Read metadata in batches of up to 100 IDs with thread/list. Refresh cached titles while the panel is open because an external rename can come from another client. Keep the last known title on a transport failure. Never use a prompt preview as a title.

The authenticated panel posts sessionId, name and requestId to /v1/actions/renameSession. Only the user can rename a connected Codex thread in a writable service. Set the absolute name with thread/name/set outside the database transaction. Refresh the panel after Codex confirms the write. A timeout leaves the outcome unknown.

The change ships with the binary. Rolling back leaves Codex titles intact. No database migration or change to the agent protocol is required. Verify rendering, authorization and both rename directions with an isolated Codex profile.
