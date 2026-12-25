package codex

import (
	"crypto/rand"
	"encoding/json"
	"strconv"
	"strings"

	"agent-desk/internal/contract"
)

type tool struct {
	Name, Op, Description, Required, Optional string
}

var tools = []tool{
	{"list_resources", "resources", "List shared resources and check notificationEnabled before using background mode. Follow the cursor until exhausted. Check descriptions before creating a name.", "", "cursor"},
	{"create_resource", "createResource", "Create a resource with limit one or return the existing resource unchanged. Use a short lowercase name and a description of up to 256 characters.", "name description", "requestId"},
	{"acquire_resource", "acquireResource", "Try to hold a resource for multi-step work. Give a reason of up to 256 characters. Keep the hold ID when running. If busy, defer work.", "name reason", "requestId"},
	{"release_resource", "releaseResource", "Release this session's manual hold using its name and hold ID.", "name hold", "requestId"},
	{"list_independent_sessions", "independent", "List open independent session IDs as the current dispatcher. Follow cursor. The snapshot covers all pages.", "", "cursor"},
	{"request_independent_pins", "requestPins", "Ask the panel user to pin all sessions in this snapshot to this dispatcher. Use a fresh batchId per user request and reuse it on retry. Does not grant access.", "snapshot batchId", "requestId"},
	{"receipts", "receipts", "Review delivery state by object and revision. Only received means confirmed.", "", "cursor"},
	{"pending", "pending", "Read notifications for this thread. Follow the cursor until exhausted.", "", "cursor"},
	{"acknowledge", "acknowledge", "Confirm processing of a specific notification.", "messageId", "requestId"},
	{"publish_question", "publish", "Ask a non-sensitive question. Reuse keys on retry. impact is blocking, decision or later.", "topicKey questionKey text impact", "title context options recommended requestId"},
	{"check_answers", "check_answers", "Read outstanding answers for this thread.", "", "cursor"},
	{"acknowledge_answer", "acknowledge_answer", "Confirm an answer without closing the question.", "messageId", "questionId requestId"},
	{"reply", "clarify", "Ask for clarification on this question.", "questionId text expectedRevision", "messageId requestId"},
	{"resolve", "resolve", "Record an explicit decision. Supply an empty string if no limitations apply.", "questionId messageId decision limitations expectedRevision", "requestId"},
	{"chat_answer", "chatAnswer", "Request confirmation of a direct user reply by turn ID. Never quote a reply here.", "questionId turnId expectedRevision", "requestId"},
	{"create_assignment", "assign", "Launch a separate worker in cwd. An existing workerId requires explicit user direction and a one-time panel grant, even when pinned.", "assignmentId taskId task criterion constraints", "workerId maxParallel cwd name due title requestId"},
	{"update_assignment", "report", "Report delivered, working, blocked, question, review or cancelled. Include due with zone for next contact.", "assignmentId status note expectedRevision", "due questionId requestId"},
	{"list_assignments", "assignments", "Read assignments and history visible to this thread.", "", "cursor"},
	{"review_assignment", "review", "Accept a final result (accepted), request rework (returned), or hold a checked result (awaiting_decision). Include the reason. Only accepted is final.", "assignmentId decision note expectedRevision", "requestId"},
	{"continue_assignment", "continue", "After an explicit user decision, send changed terms to the same worker from awaiting_decision. Record the decision in note. This grants no permission.", "assignmentId task constraints criterion note expectedRevision", "requestId"},
	{"amend_assignment", "amend", "Apply a change explicitly requested by the user. Record their instruction in note.", "assignmentId task constraints criterion note expectedRevision", "requestId"},
	{"cancel_assignment", "cancel", "Cancel an authorized assignment and explain why.", "assignmentId note expectedRevision", "requestId"},
	{"resume_assignment", "resume", "Ask the current worker to resume interrupted work. Check progress before requesting a replacement.", "assignmentId expectedRevision note", "requestId"},
	{"transfer_assignment", "transfer", "Hand over to an existing worker only with explicit user direction and a one-time panel grant.", "assignmentId workerId expectedRevision", "requestId"},
}

func catalog() []any {
	list := make([]any, 0, len(tools))
	for _, t := range tools {
		props := map[string]any{}
		for _, name := range strings.Fields(t.Required + " " + t.Optional) {
			props[name] = t.schema(name)
		}
		spec := map[string]any{"type": "object", "properties": props, "additionalProperties": false}
		if t.Required != "" {
			spec["required"] = strings.Fields(t.Required)
		}
		list = append(list, map[string]any{"name": t.Name, "description": t.Description, "inputSchema": spec, "annotations": map[string]bool{"readOnlyHint": t.Required == ""}})
	}
	return list
}

func (t tool) freshRequest() bool {
	return t.Op == "createResource" || t.Op == "acquireResource"
}

func (t tool) schema(name string) map[string]any {
	switch name {
	case "expectedRevision":
		return map[string]any{"type": "integer", "minimum": 0}
	case "maxParallel":
		return map[string]any{"type": "integer", "minimum": 1}
	case "options":
		return map[string]any{"type": "array", "items": map[string]string{"type": "string"}, "minItems": 2, "maxItems": 8, "uniqueItems": true}
	case "requestId":
		if t.freshRequest() {
			return map[string]any{"type": "string", "format": "uuid", "description": "Omit for a new attempt. To replay a specific request, supply the same UUID on the first call and its retries."}
		}
		return map[string]any{"type": "string", "format": "uuid", "description": "Omit to generate a stable UUID automatically. Retry with identical arguments."}
	}
	return map[string]any{"type": "string"}
}

func (t tool) command(actor string, args map[string]json.RawMessage) (contract.Command, error) {
	invalid := contract.Fail("invalid_request")
	fields := map[string]string{}
	for _, name := range strings.Fields(t.Required + " " + t.Optional) {
		raw, ok := args[name]
		if !ok {
			continue
		}
		v, valid := field(name, raw)
		if !valid {
			return contract.Command{}, invalid
		}
		fields[name] = v
	}
	if len(fields) != len(args) {
		return contract.Command{}, invalid
	}
	for _, name := range strings.Fields(t.Required) {
		if _, ok := fields[name]; !ok {
			return contract.Command{}, invalid
		}
	}
	id := t.requestID(actor, fields)
	return contract.Command{Actor: actor, Op: t.Op, Key: id, Fields: fields}, nil
}

func (t tool) requestID(actor string, fields map[string]string) string {
	id := fields["requestId"]
	delete(fields, "requestId")
	if id != "" {
		return id
	}
	if t.freshRequest() {
		return key(actor, t.Op+rand.Text(), fields)
	}
	return key(actor, t.Op, fields)
}

func field(name string, raw json.RawMessage) (string, bool) {
	switch name {
	case "expectedRevision", "maxParallel":
		n, err := strconv.Atoi(string(raw))
		return string(raw), err == nil && (n > 0 || n == 0 && name == "expectedRevision")
	case "options":
		return string(raw), validOptions(raw)
	}
	return textValue(name, raw)
}

func textValue(name string, raw json.RawMessage) (string, bool) {
	var s string
	if string(raw) == "null" || json.Unmarshal(raw, &s) != nil || len(s) > 64<<10 {
		return "", false
	}
	if name == "requestId" {
		return s, threadPattern.MatchString(s)
	}
	return s, name == "limitations" || strings.TrimSpace(s) != ""
}

func validOptions(raw json.RawMessage) bool {
	var values []string
	if json.Unmarshal(raw, &values) != nil || len(values) < 2 || len(values) > 8 || len(raw) > 64<<10 {
		return false
	}
	seen := map[string]bool{}
	for _, v := range values {
		if seen[v] || strings.TrimSpace(v) == "" {
			return false
		}
		seen[v] = true
	}
	return true
}
