package web

import (
	"agent-desk/internal/contract"
	"net/http"
	"regexp"
	"slices"
	"strings"
)

var uuid = regexp.MustCompile("^[a-fA-F0-9]{8}(-[a-fA-F0-9]{4}){3}-[a-fA-F0-9]{12}$")
var allowed = map[string]string{
	"createResource":   "name description limit",
	"setResourceLimit": "name limit expectedRevision",
	"deleteResource":   "name expectedRevision",
	"replace":          "assignmentId expectedRevision cwd stopped",
	"setLanguage":      "language",
	"decidePins":       "reference decision",
	"reconcileLaunch":  "operationId outcome reference",
	"draft":            "questionId expectedRevision draftRevision text",
	"dismissQuestion":  "questionId expectedRevision draftRevision",
	"answer":           "questionId expectedRevision draftRevision text correction chatCandidate",
	"archive":          "topicId expectedRevision", "restore": "topicId expectedRevision", "archiveResolved": "",
	"grant": "dispatcherId workerId mode assignmentId", "pin": "dispatcherId workerId", "detach": "dispatcherId workerId",
	"amend": "assignmentId expectedRevision task criterion constraints note", "cancel": "assignmentId expectedRevision note", "transfer": "assignmentId expectedRevision workerId",
	"previewCleanup": "days", "cleanup": "previewId", "retention": "days",
	"promoteDispatcher": "sessionId host target", "startDispatcher": "name cwd host target", "retry": "messageId",
	"focusSession":  "sessionId",
	"renameSession": "sessionId name",
}

func (s *Server) action(w http.ResponseWriter, r *http.Request) {
	op := r.PathValue("op")
	keys, ok := allowed[op]
	if !ok {
		failure(w, contract.Fail("forbidden"), "")
		return
	}
	if err := r.ParseForm(); err != nil {
		failure(w, contract.Fail("invalid_request"), "")
		return
	}
	key := r.PostForm.Get("requestId")
	if !uuid.MatchString(key) {
		failure(w, contract.Fail("invalid_request"), "")
		return
	}
	f, err := params(r.PostForm, "requestId "+keys)
	if err != nil {
		failure(w, err, key)
		return
	}
	delete(f, "requestId")
	if protected(f) {
		failure(w, contract.Fail("invalid_request"), key)
		return
	}
	result, err := s.call(r.Context(), contract.Command{Op: op, Key: key, Fields: f, Actor: "user"})
	if err != nil {
		s.actionError(w, r, err, key, f)
		return
	}
	if op == "renameSession" {
		s.rememberName(f["sessionId"], strings.TrimSpace(f["name"]))
		s.Refresh()
	}
	result["op"] = op
	result["days"] = f["days"]
	answer(w, result)
}

func params(values map[string][]string, keys string) (map[string]string, error) {
	fields := map[string]string{}
	for k, v := range values {
		if !slices.Contains(strings.Fields(keys), k) || len(v) != 1 || len(v[0]) > 65536 {
			return nil, contract.Fail("invalid_request")
		}
		fields[k] = v[0]
	}
	return fields, nil
}

func (s *Server) operation(w http.ResponseWriter, r *http.Request) {
	result, err := s.call(r.Context(), contract.Command{Op: "operation", Actor: "user", Fields: map[string]string{"operationId": r.PathValue("id")}})
	if err != nil {
		failure(w, err, "")
		return
	}
	answer(w, result)
}

func answer(w http.ResponseWriter, result contract.Result) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if result["status"] == "pending" {
		w.WriteHeader(http.StatusAccepted)
	}
	render(w, "result", result)
}

func failure(w http.ResponseWriter, err error, key string) {
	type issue struct {
		status  int
		message string
	}
	reasons := map[string]issue{
		"capacity_reached":      {422, "Wait until the resource has no holders or queued requests."},
		"invalid_language":      {422, "Choose English or Russian."},
		"invalid_name":          {422, "Enter a single line of 1 to 128 characters."},
		"target_required":       {422, "Open the panel in the target window and try launching again."},
		"host_unavailable":      {422, "Environment unavailable. Check the service settings."},
		"cwd_denied":            {422, "Cannot launch in this directory. Choose a directory under the allowed root."},
		"launch_disabled":       {422, "Session launches are disabled. Check the service configuration."},
		"invalid_request":       {400, "Check the request fields and size."},
		"forbidden":             {403, "Action unavailable. Check the owner and panel address."},
		"unauthenticated":       {401, "Reopen the panel through Agent Desk."},
		"not_found":             {404, "Record not found."},
		"confirmation_required": {422, "The original does not match or has expired. Check the chat and refresh the card."},
		"stale_revision":        {409, "Data changed. Compare versions before submitting."},
		"duplicate_key":         {409, "This request already ran with different data."},
		"invalid_transition":    {422, "Action unavailable in the current state."},
		"unavailable":           {503, "Service unavailable. Try again later."},
	}
	code := err.Error()
	reason, ok := reasons[code]
	if !ok {
		code = "unavailable"
		reason = reasons[code]
	}
	http.Error(w, translate(w.Header().Get("Content-Language"), reason.message)+" "+code+" "+key, reason.status)
}

func protected(fields map[string]string) bool {
	for _, v := range fields {
		if contract.Sensitive(v) {
			return true
		}
	}
	return false
}

func (s *Server) actionError(w http.ResponseWriter, r *http.Request, err error, key string, f map[string]string) {
	if err.Error() != "forbidden" || f["workerId"] == "" {
		failure(w, err, key)
		return
	}
	page, e := s.call(r.Context(), contract.Command{Op: "sessions", Actor: "user", Fields: map[string]string{"sessionId": f["workerId"]}})
	if e != nil || s.populateNames(r.Context(), page) != nil {
		failure(w, err, key)
		return
	}
	names := page["names"].(map[string]string)
	for _, item := range rows(page["sessions"]) {
		if owner, _ := item["owner"].(string); owner != "" {
			http.Error(w, translate(w.Header().Get("Content-Language"), "Current dispatcher —")+" "+names[owner], http.StatusForbidden)
			return
		}
	}
	failure(w, err, key)
}
