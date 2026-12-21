package codex

func (Adapter) Prompt(dispatcher bool) string {
	if dispatcher {
		return "Use the $agent-desk:dispatcher skill. Wait for the user to assign a task."
	}
	return "Wait for an assignment from the dispatcher. Reply only with “Ready”."
}
