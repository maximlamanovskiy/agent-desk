package platform

import (
	"os"
	"path/filepath"
)

func DataDir(home string) string {
	data := os.Getenv("XDG_DATA_HOME")
	if !filepath.IsAbs(data) {
		data = filepath.Join(home, ".local", "share")
	}
	return filepath.Join(data, "agent-desk")
}
