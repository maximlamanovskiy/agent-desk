package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"
	"testing"
	"time"
)

type fields = map[string]any

type rehearsal struct {
	*testing.T
	binary, root string
	client       *http.Client
	origin, csrf string
}

func TestAssignmentAcrossRestart(t *testing.T) {
	t.Parallel()
	binary := os.Getenv("AGENT_DESK_TEST_BINARY")
	if binary == "" {
		t.Skip("run make integration to exercise the compiled CLI")
	}
	root, err := os.MkdirTemp("", "desk-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(root) })
	r := rehearsal{T: t, binary: binary, root: root}
	stop := r.start()
	dispatcher, other, worker := r.launch("Thread"), r.launch("Other"), requestID()
	r.hook(worker, "")
	r.contains("sessions", "Thread")
	r.contains("sessions", "Other")
	r.post("grant", url.Values{"dispatcherId": {dispatcher}, "workerId": {worker}, "assignmentId": {"a"}, "mode": {"once"}})
	a := r.mcp(dispatcher, "create_assignment", fields{"taskId": "t", "maxParallel": 1, "assignmentId": "a", "workerId": worker, "task": "Build", "criterion": "screens", "constraints": "local"})
	notice := r.message(worker, "assign")
	if len(r.mcp(other, "pending", fields{})["messages"].([]any)) != 0 {
		t.Fatal("wrong dispatcher received notification")
	}
	r.mcp(worker, "acknowledge", fields{"messageId": notice["messageId"]})
	for _, stage := range []string{"delivered", "working"} {
		a = r.mcp(worker, "update_assignment", fields{"assignmentId": "a", "status": stage, "note": stage, "expectedRevision": a["revision"]})
	}
	card := r.mcp(worker, "publish_question", fields{"topicKey": "t", "questionKey": "q", "text": "Include screenshots?", "impact": "blocking"})
	form := url.Values{"questionId": {card["questionId"].(string)}, "expectedRevision": {fmt.Sprint(card["revision"])}, "text": {"No"}, "draftRevision": {"0"}}
	r.post("draft", form)
	r.contains("questions", "Include screenshots?")
	stop()
	stop = r.start()
	r.contains("questions", ">No</textarea>")
	form.Set("draftRevision", "1")
	r.post("answer", form)
	r.resolve(worker)
	held := r.review(dispatcher, worker, a)
	stop()
	r.start()
	r.waiting(dispatcher, worker, held)
	next := r.proceed(dispatcher, other, held)
	r.finish(dispatcher, worker, next)
	r.contains("assignments", "no screenshots")
	r.contains("sessions", "Thread")
	r.contains("settings", "Technical event retention")
	r.bulkPins(dispatcher, worker)
	r.isolation(dispatcher, worker)
	r.recovery(dispatcher)
}

func (r *rehearsal) bulkPins(dispatcher, worker string) {
	r.Helper()
	r.hook(requestID(), "")
	view := r.mcp(dispatcher, "list_independent_sessions", fields{})
	if len(view["sessionIds"].([]any)) != 2 {
		r.Fatal(view)
	}
	args := fields{"snapshot": view["snapshot"], "batchId": "demo"}
	request := r.mcp(dispatcher, "request_independent_pins", args)
	ref := request["reference"].(string)
	r.contains("sessions", ref)
	r.contains("sessions", "Pin listed sessions")
	if len(r.mcp(dispatcher, "list_assignments", fields{})["pins"].([]any)) != 0 {
		r.Fatal("pinned without consent")
	}
	r.post("decidePins", url.Values{"reference": {ref}, "decision": {"pin"}})
	r.post("detach", url.Values{"dispatcherId": {dispatcher}, "workerId": {worker}})
	r.mcp(dispatcher, "request_independent_pins", args)
	pins := r.mcp(dispatcher, "list_assignments", fields{})["pins"].([]any)
	if len(pins) != 1 || pins[0].(fields)["workerId"] == worker {
		r.Fatal(pins)
	}
}

func (r *rehearsal) resolve(worker string) {
	r.Helper()
	msg := r.mcp(worker, "check_answers", fields{})["answers"].([]any)[0].(fields)
	if msg["text"] != "No" {
		r.Fatal("answer changed")
	}
	r.mcp(worker, "resolve", fields{"questionId": msg["questionId"], "messageId": msg["messageId"], "decision": "No screenshots", "limitations": "local", "expectedRevision": msg["revision"]})
	r.contains("history", "No screenshots")
}

func (r *rehearsal) review(dispatcher, worker string, a fields) fields {
	r.Helper()
	amend := r.mcp(worker, "amend_assignment", fields{"assignmentId": "a", "task": "Build", "criterion": "no screenshots", "constraints": "local", "note": "change", "expectedRevision": a["revision"]})
	report := r.mcp(worker, "update_assignment", fields{"assignmentId": "a", "status": "review", "note": "checked", "expectedRevision": amend["revision"]})
	notice := r.message(dispatcher, "amend")
	if notice["revision"] != amend["revision"] {
		r.Fatal("stale notice")
	}
	r.mcp(dispatcher, "acknowledge", fields{"messageId": notice["messageId"]})
	receipt := r.mcp(worker, "receipts", fields{})["messages"].([]any)
	if !received(receipt, notice["messageId"]) {
		r.Fatal("missing receipt")
	}
	current := r.mcp(dispatcher, "list_assignments", fields{})["assignments"].([]any)[0].(fields)
	if current["criterion"] != "no screenshots" || current["revision"] != report["revision"] {
		r.Fatal("outdated review")
	}
	return r.mcp(dispatcher, "review_assignment", fields{"assignmentId": "a", "decision": "awaiting_decision", "note": "Approve packaging?", "expectedRevision": current["revision"]})
}

func (r *rehearsal) noAssignmentNotice(worker string) {
	r.Helper()
	for _, v := range r.mcp(worker, "pending", fields{})["messages"].([]any) {
		if v.(fields)["objectId"] == "a" {
			r.Fatal("unexpected assignment notice", v)
		}
	}
}

func (r *rehearsal) waiting(d, w string, held fields) {
	r.Helper()
	a := r.mcp(w, "list_assignments", fields{})["assignments"].([]any)[0].(fields)
	if a["stage"] != "awaiting_decision" || a["workerId"] != w || a["dispatcherId"] != d || a["revision"] != held["revision"] {
		r.Fatal("lost waiting assignment")
	}
	r.noAssignmentNotice(w)
	r.reject(d, "create_assignment", fields{"taskId": "t", "assignmentId": "extra", "task": "Check", "criterion": "done", "constraints": "local", "cwd": r.root}, "capacity_reached")
	r.reject(d, "resume_assignment", fields{"assignmentId": "a", "expectedRevision": a["revision"], "note": "retry"}, "invalid_transition")
	r.waitingPanel()
}

func (r *rehearsal) waitingPanel() {
	r.Helper()
	panel := r.httpCall("/v1/view/assignments", nil)
	if !strings.Contains(panel, "Awaiting decision") || !strings.Contains(panel, "/actions/cancel") || strings.Contains(panel, "/actions/transfer") || strings.Contains(panel, "/actions/amend") {
		r.Fatal("incorrect waiting controls")
	}
	r.post("setLanguage", url.Values{"language": {"ru"}})
	r.contains("assignments", "Ожидает решения")
	r.post("setLanguage", url.Values{"language": {"en"}})
}

func (r *rehearsal) proceed(d, other string, held fields) fields {
	r.Helper()
	args := fields{"assignmentId": "a", "task": "Package", "constraints": "local only", "criterion": "archive", "note": "User approved packaging", "expectedRevision": held["revision"]}
	r.reject(other, "continue_assignment", args, "forbidden")
	r.reject(d, "continue_assignment", fields{"assignmentId": "a", "task": held["task"], "criterion": held["criterion"], "constraints": held["constraints"], "note": "No changes", "expectedRevision": held["revision"]}, "invalid_transition")
	next := r.mcp(d, "continue_assignment", args)
	if !reflect.DeepEqual(next, r.mcp(d, "continue_assignment", args)) {
		r.Fatal("continuation retry changed the result")
	}
	args["note"] = "stale"
	r.reject(d, "continue_assignment", args, "stale_revision")
	if next["stage"] != "working" || next["termsVersion"] != float64(3) || next["workerId"] != held["workerId"] {
		r.Fatal("wrong continuation")
	}
	r.contains("assignments", "User approved packaging")
	return next
}

func (r *rehearsal) finish(dispatcher, worker string, next fields) {
	r.Helper()
	msg := r.message(worker, "continue")
	if msg["revision"] != next["revision"] || msg["objectId"] != "a" || msg["sender"] != dispatcher {
		r.Fatal("wrong continuation notice")
	}
	r.mcp(worker, "acknowledge", fields{"messageId": msg["messageId"]})
	r.noAssignmentNotice(worker)
	current := r.mcp(worker, "update_assignment", fields{"assignmentId": "a", "status": "review", "note": "archive ready", "expectedRevision": next["revision"]})
	args := fields{"assignmentId": "a", "decision": "accepted", "note": "ok", "expectedRevision": current["revision"]}
	result := r.mcp(dispatcher, "review_assignment", args)
	if result["stage"] != "accepted" || !reflect.DeepEqual(result, r.mcp(dispatcher, "review_assignment", args)) {
		r.Fatal("acceptance retry changed the result")
	}
	r.reject(dispatcher, "continue_assignment", fields{"assignmentId": "a", "task": "Publish", "criterion": "release", "constraints": "private", "note": "too late", "expectedRevision": result["revision"]}, "invalid_transition")
}

func received(messages []any, id any) bool {
	for _, v := range messages {
		item := v.(fields)
		if item["messageId"] == id && item["state"] == "received" {
			return true
		}
	}
	return false
}

func (r *rehearsal) message(actor, subject string) fields {
	r.Helper()
	for _, v := range r.mcp(actor, "pending", fields{})["messages"].([]any) {
		if row := v.(fields); row["subject"] == subject {
			return row
		}
	}
	r.Fatalf("missing %s notification", subject)
	return nil
}

func requestID() string {
	var b [16]byte
	rand.Read(b[:])
	b[6] = b[6]&15 | 64
	b[8] = b[8]&63 | 128
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[:4], b[4:6], b[6:8], b[8:10], b[10:])
}

func (r *rehearsal) command(ctx context.Context, op string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, r.binary, op)
	cmd.Env = []string{"HOME=" + r.root, "AGENT_DESK_PROFILE=" + r.root, "AGENT_DESK_LAUNCH=dry", "PATH=" + os.Getenv("PATH")}
	cmd.WaitDelay = 5 * time.Second
	return cmd
}

func (r *rehearsal) start() func() {
	jobs, err := resourceRoot(r.root)
	if err != nil {
		r.Fatal(err)
	}
	r.Cleanup(func() { _ = os.RemoveAll(jobs) })
	r.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	cmd := r.command(ctx, "serve")
	cmd.Cancel = func() error { return cmd.Process.Signal(os.Interrupt) }
	if err := cmd.Start(); err != nil {
		cancel()
		r.Fatal(err)
	}
	stopped := false
	stop := func() {
		if stopped {
			return
		}
		stopped = true
		cancel()
		if err := cmd.Wait(); err != nil && err != context.Canceled {
			r.Error(err)
		}
	}
	r.Cleanup(stop)
	r.client, r.origin, r.csrf = connect(r.T, socket(filepath.Join(r.root, "desk.sock")))
	return stop
}

func (r *rehearsal) httpCall(path string, form url.Values) string {
	r.Helper()
	method := http.MethodGet
	if form != nil {
		method = http.MethodPost
	}
	req, err := http.NewRequestWithContext(r.Context(), method, r.origin+path, strings.NewReader(form.Encode()))
	if err != nil {
		r.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Origin", r.origin)
	req.Header.Set("X-CSRF-Token", r.csrf)
	resp, err := r.client.Do(req)
	if err != nil {
		r.Fatal(err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil || resp.StatusCode >= 300 {
		r.Fatalf("%s HTTP %d: %v", path, resp.StatusCode, err)
	}
	return string(body)
}

func (r *rehearsal) post(op string, form url.Values) string {
	r.Helper()
	form.Set("requestId", requestID())
	return r.httpCall("/v1/actions/"+op, form)
}

func (r *rehearsal) contains(section, want string) {
	r.Helper()
	if !strings.Contains(r.httpCall("/v1/view/"+section, nil), want) {
		r.Fatalf("%s missing %q", section, want)
	}
}

func (r *rehearsal) launch(name string) string {
	r.Helper()
	result := r.post("startDispatcher", url.Values{"cwd": {r.root}, "name": {name}})
	match := regexp.MustCompile(`data-operation="([^"]+)"`).FindStringSubmatch(result)
	if len(match) != 2 {
		r.Fatal("missing operation")
	}
	id := requestID()
	r.awaitLaunch(match[1])
	r.hook(id, match[1])
	r.contains("sessions", `id="group-`+id+`"`)
	return id
}

func (r *rehearsal) awaitLaunch(id string) {
	r.Helper()
	addr := url.URL{Scheme: "file", Path: filepath.Join(r.root, "desk.sqlite3")}
	db, err := sql.Open("sqlite3", addr.String()+"?mode=ro&_pragma=busy_timeout(3000)")
	if err != nil {
		r.Fatal(err)
	}
	defer db.Close()
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		var detail string
		err = db.QueryRowContext(r.Context(), "SELECT detail FROM desk_launches WHERE id=?", id).Scan(&detail)
		if err != nil {
			r.Fatal(err)
		}
		if detail == "awaiting" {
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	r.Fatal("launch never reached the awaiting state")
}

func (r *rehearsal) hook(actor, launch string) {
	r.Helper()
	r.hookEvent(actor, launch, "SessionStart")
}

func (r *rehearsal) hookEvent(actor, launch, event string) {
	r.Helper()
	cmd := r.command(r.Context(), "hook")
	cmd.Env = append(cmd.Env, "AGENT_DESK_LAUNCH_ID="+launch)
	cmd.Stdin = bytes.NewReader(r.encode(fields{"hook_event_name": event, "session_id": actor, "cwd": r.root}))
	if err := cmd.Run(); err != nil {
		r.Fatal(err)
	}
}

func (r *rehearsal) encode(value any) []byte {
	r.Helper()
	data, err := json.Marshal(value)
	if err != nil {
		r.Fatal(err)
	}
	return data
}

func (r *rehearsal) mcp(actor, tool string, args fields) fields {
	r.Helper()
	return r.callMCP(actor, tool, args, false)
}

func (r *rehearsal) callMCP(actor, tool string, args fields, wantError bool) fields {
	r.Helper()
	params := fields{"_meta": fields{"threadId": actor}, "name": tool, "arguments": args}
	cmd := r.command(r.Context(), "mcp")
	cmd.Stdin = bytes.NewReader(r.encode(fields{"jsonrpc": "2.0", "id": 1, "method": "tools/call", "params": params}))
	out, err := cmd.Output()
	if err != nil {
		r.Fatal(err)
	}
	var res struct {
		Result struct {
			IsError bool
			Content []struct{ Text string }
		}
	}
	if err = json.Unmarshal(out, &res); err != nil || res.Result.IsError != wantError || len(res.Result.Content) != 1 {
		r.Fatalf("MCP %s failed: %v", tool, err)
	}
	var value fields
	if err = json.Unmarshal([]byte(res.Result.Content[0].Text), &value); err != nil {
		r.Fatal(err)
	}
	return value
}
