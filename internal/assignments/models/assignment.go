package models

type Assignment struct {
	ID, TaskID, Dispatcher, Worker, Successor string
	Title, Task, Criterion, Constraints       string
	Stage, Reason, Note, Due, QuestionID      string
	Actor, Created                            string
	CreatedWorker                             bool
	Revision, TermsVersion                    int
	LegacyName, LegacyKey, LegacyRequest      string
}
