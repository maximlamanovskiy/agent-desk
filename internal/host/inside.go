package host

import (
	"os"
	"path/filepath"
)

func Inside(root, path string) bool {
	resolved, err := filepath.EvalSymlinks(path)
	if err != nil || !filepath.IsAbs(resolved) {
		return false
	}
	relative, err := filepath.Rel(root, resolved)
	if err != nil || !filepath.IsLocal(relative) || relative == "." {
		return false
	}
	info, err := os.Stat(resolved)
	return err == nil && info.IsDir()
}
