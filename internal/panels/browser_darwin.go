package panels

import (
	"context"
	"os/exec"
	"strings"
)

type Browser struct{}

func (Browser) Open(ctx context.Context, page Page) error {
	cmd := exec.CommandContext(ctx, "osascript", "-e", "open location (read (POSIX file \"/dev/stdin\") as «class utf8»)")
	cmd.Stdin = strings.NewReader(page.address("desktop", ""))
	return cmd.Run()
}

func BrowserFile(Page) (string, error) { return "", nil }
