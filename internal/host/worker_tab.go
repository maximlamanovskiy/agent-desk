package host

import "context"

type WorkerTab struct {
	Window, Reference, Surface, Connection string
	Selection                              string
}

type TabCloser interface {
	CanClose(context.Context, WorkerTab) bool
	Close(context.Context, WorkerTab) error
}
