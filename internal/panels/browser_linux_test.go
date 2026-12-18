package panels

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPrivateBrowserFile(t *testing.T) {
	runtimeDir := t.TempDir()
	t.Setenv("XDG_RUNTIME_DIR", runtimeDir)
	page := Page{Origin: "http://127.0.0.1:12345", Code: "test-secret", Section: "questions"}
	name, e := BrowserFile(page)
	if e != nil {
		t.Fatal(e)
	}
	if filepath.Dir(name) != runtimeDir || strings.Contains(name, page.Code) {
		t.Fatal("unexpected browser handoff path")
	}
	info, e := os.Stat(name)
	if e != nil || info.Mode().Perm() != 0600 {
		t.Fatal("handoff must be private")
	}
	b, e := os.ReadFile(name)
	if e != nil || !strings.Contains(string(b), "section=questions#test-secret") {
		t.Fatal("missing destination")
	}
}
