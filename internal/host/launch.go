package host

import "context"

type Launch struct {
	OnThread                      func(context.Context, string) error
	ID, CWD, Name, Target, Prompt string
	Dispatcher                    bool
}
