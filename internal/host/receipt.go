package host

type Receipt struct {
	Reference, ThreadID string
	Worker              *WorkerTab
}
