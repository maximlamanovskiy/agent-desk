package assignments

import (
	"agent-desk/internal/assignments/models"
	"agent-desk/internal/contract"
)

func recoverWorker(a models.Assignment, c contract.Command) (models.Assignment, string, error) {
	if a.Worker == "" || a.Stage == review {
		return a, "", contract.Fail("invalid_transition")
	}
	if c.Op == "resume" {
		if !required(c.Fields, "note") {
			return a, "", contract.Fail("invalid_request")
		}
		return a, a.Worker, nil
	}
	if !a.ResumeRequested || c.Fields["stopped"] != "yes" {
		return a, "", contract.Fail("invalid_transition")
	}
	a.Stage, a.Worker, a.CreatedWorker = reserved, "", false
	a.Reason, a.QuestionID = "", ""
	return a, a.Dispatcher, nil
}
