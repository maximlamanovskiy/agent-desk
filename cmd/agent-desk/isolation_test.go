package main

import (
	"fmt"
	"net/url"
	"regexp"
)

func (r *rehearsal) isolation(d, w string) {
	r.Helper()
	bulk := r.mcp(d, "list_assignments", fields{})["pins"].([]any)[0].(fields)["workerId"].(string)
	r.post("pin", url.Values{"dispatcherId": {d}, "workerId": {w}})
	for _, id := range []string{w, bulk} {
		r.contains("sessions?sessionId="+id, "Allow once")
	}
	grant := url.Values{"dispatcherId": {d}, "workerId": {w}, "assignmentId": {"p"}, "mode": {"once"}}
	r.reject(d, "grant", fields{"dispatcherId": d, "workerId": w, "assignmentId": "p", "mode": "once"}, "invalid_request")
	args := fields{"taskId": "pins", "assignmentId": "p", "task": "Check", "criterion": "done", "constraints": "local"}
	for _, id := range []string{bulk, w} {
		args["workerId"] = id
		r.reject(d, "create_assignment", args, "forbidden")
	}
	r.post("grant", grant)
	args["assignmentId"] = "wrong"
	r.reject(d, "create_assignment", args, "forbidden")
	args["assignmentId"] = "p"
	r.mcp(d, "create_assignment", args)
	transfer := fields{"assignmentId": "p", "workerId": bulk, "expectedRevision": 1}
	r.reject(d, "transfer_assignment", transfer, "forbidden")
	grant.Set("workerId", bulk)
	r.post("grant", grant)
	r.mcp(d, "transfer_assignment", transfer)
	r.mcp(bulk, "update_assignment", fields{"assignmentId": "p", "status": "delivered", "note": "ready", "expectedRevision": 2})
	transfer["workerId"], transfer["expectedRevision"] = w, 3
	r.reject(d, "transfer_assignment", transfer, "forbidden")
	if len(r.mcp(d, "list_assignments", fields{})["pins"].([]any)) != 2 {
		r.Fatal("lost monitoring pin")
	}
}

func (r *rehearsal) reject(actor, tool string, args fields, code string) {
	r.Helper()
	if got := r.callMCP(actor, tool, args, true)["code"]; got != code {
		r.Fatalf("%s: got %v, want %s", tool, got, code)
	}
}

func (r *rehearsal) recovery(d string) {
	r.Helper()
	args := fields{"taskId": "limited", "maxParallel": 1, "assignmentId": "recovery", "task": "Check", "criterion": "done", "constraints": "local", "cwd": r.root}
	launch := r.mcp(d, "create_assignment", args)
	w := requestID()
	r.awaitLaunch(launch["operationId"].(string))
	r.hook(w, launch["operationId"].(string))
	r.mcp(w, "update_assignment", fields{"assignmentId": "recovery", "status": "delivered", "note": "ready", "expectedRevision": 2})
	resume := fields{"assignmentId": "recovery", "expectedRevision": 3, "note": "continue"}
	r.mcp(d, "resume_assignment", resume)
	r.mcp(d, "resume_assignment", resume)
	if msg := r.message(w, "resume"); msg["revision"] != float64(4) {
		r.Fatal(msg)
	}
	r.mcp(w, "update_assignment", fields{"assignmentId": "recovery", "status": "working", "note": "resumed", "expectedRevision": 4})
	r.hookEvent(w, "", "SessionEnd")
	resume["expectedRevision"] = 5
	a := r.mcp(d, "resume_assignment", resume)
	r.contains("assignments", "Start a new worker with the same terms")
	r.reject(d, "replace", fields{"assignmentId": "recovery", "expectedRevision": 6, "cwd": r.root, "stopped": "yes"}, "invalid_request")
	op := r.replace(a)
	args["assignmentId"] = "extra"
	r.reject(d, "create_assignment", args, "capacity_reached")
	r.awaitLaunch(op)
	next := requestID()
	r.hook(next, op)
	report := fields{"assignmentId": "recovery", "status": "delivered", "note": "ready", "expectedRevision": 8}
	r.hook(w, "")
	r.reject(w, "update_assignment", report, "forbidden")
	current := r.mcp(next, "update_assignment", report)
	for _, key := range []string{"assignmentId", "taskId", "task", "criterion", "constraints", "termsVersion"} {
		if current[key] != a[key] {
			r.Fatalf("replacement changed %s", key)
		}
	}
}

func (r *rehearsal) replace(a fields) string {
	r.Helper()
	result := r.post("replace", url.Values{"assignmentId": {"recovery"}, "expectedRevision": {fmt.Sprint(a["revision"])}, "stopped": {"yes"}, "cwd": {r.root}})
	match := regexp.MustCompile(`data-operation="([^"]+)"`).FindStringSubmatch(result)
	if len(match) != 2 {
		r.Fatal("missing replacement launch")
	}
	return match[1]
}
