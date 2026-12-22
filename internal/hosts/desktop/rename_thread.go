package desktop

import (
	"context"
	"time"
)

func (Host) RenameThread(ctx context.Context, id, name string) error {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	c, err := connect(ctx)
	if err != nil {
		return err
	}
	defer c.close()
	return c.call(2, "thread/name/set", params{"threadId": id, "name": name}, new(params))
}
