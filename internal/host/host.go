package host

import (
	"context"
	"errors"
)

var ErrNotStarted = errors.New("host did not start a conversation")

type SessionHost interface {
	ValidateTarget(string) error
	ValidateReference(string) error
	Launch(context.Context, Launch) (Receipt, error)
}
type Focuser interface {
	Focus(context.Context, string) error
}
type AgentAdapter interface {
	ValidateProfile() error
	ID() string
	Prompt(bool) string
	Command(Launch) (string, error)
	Notify(context.Context, string, string) string
	Enabled() bool
}
