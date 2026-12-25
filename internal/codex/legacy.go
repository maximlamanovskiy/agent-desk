package codex

import (
	"encoding/json"

	"agent-desk/internal/contract"
)

var aliases = map[string]string{
	"topic_key": "topicKey", "question_key": "questionKey", "topic_context": "context", "question": "text",
	"recommended_option": "recommended", "message_id": "messageId", "question_id": "questionId",
	"assignment_id": "assignmentId", "task_key": "taskId", "executor_thread_id": "workerId",
	"executor_name": "name", "expected_revision": "expectedRevision", "next_contact": "due",
}

func normalize(p parameters) (parameters, error) {
	switch p.Name {
	case "list_resources", "create_resource", "acquire_resource", "release_resource":
		return p, nil
	}
	fields := map[string]json.RawMessage{}
	legacy := false
	for name, value := range p.Args {
		if alias, ok := aliases[name]; ok {
			name = alias
			legacy = true
		}
		if fields[name] != nil {
			return p, contract.Fail("invalid_request")
		}
		fields[name] = value
	}
	if legacy {
		adapt(p.Name, fields)
	}
	p.Args = fields
	return p, nil
}

func adapt(name string, fields map[string]json.RawMessage) {
	switch name {
	case "publish_question":
		if fields["impact"] == nil {
			fields["impact"] = json.RawMessage(`"decision"`)
		}
	case "create_assignment":
		if fields["assignmentId"] == nil {
			fields["assignmentId"] = fields["taskId"]
		}
		if fields["constraints"] == nil {
			fields["constraints"] = fields["note"]
		}
		delete(fields, "note")
	case "update_assignment":
		delete(fields, "event_key")
	case "reply":
		delete(fields, "reply_key")
	}
}
