package panels

import (
	"context"
	"errors"
	"html"
	"os"
	"os/exec"
	"path/filepath"
	"time"
)

type Browser struct{}

func (Browser) Open(ctx context.Context, page Page) error {
	if !filepath.IsAbs(page.File) {
		return errors.New("missing private browser handoff file")
	}
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	if err := exec.CommandContext(ctx, "xdg-open", page.File).Run(); err != nil {
		return errors.New("cannot open Agent Desk: check xdg-open and the graphical session")
	}
	return nil
}
func BrowserFile(page Page) (string, error) {
	dir := os.Getenv("XDG_RUNTIME_DIR")
	if !filepath.IsAbs(dir) {
		dir = os.TempDir()
	}
	file, err := os.CreateTemp(dir, "agent-desk-*.html")
	if err != nil {
		return "", err
	}
	name := file.Name()
	time.AfterFunc(time.Minute, func() { _ = os.Remove(name) })
	address := html.EscapeString(page.address("desktop", ""))
	_, writeErr := file.WriteString(`<!doctype html><meta charset="utf-8"><meta name="referrer" content="no-referrer"><meta http-equiv="refresh" content="0;url=` + address + `"><title>Agent Desk</title>`)
	return name, errors.Join(writeErr, file.Close())
}
