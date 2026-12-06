// Package portable identifies a paired PicoClaw installation by its layout.
package portable

import (
	"io"
	"os"
	"path/filepath"
	"strings"
)

const (
	MarkerName     = ".picoclaw-portable"
	MarkerContents = "PicoClaw portable installation v1\n"
)

// Paths locates the portable data and temporary directories from an absolute
// path to an executable in bin. Neither directory needs to exist yet.
func Paths(executable string) (dataHome, tempDir string) {
	bin := filepath.Dir(executable)
	if !filepath.IsAbs(executable) || !strings.EqualFold(filepath.Base(bin), "bin") {
		return "", ""
	}
	root := filepath.Dir(bin)
	if !validMarker(filepath.Join(root, MarkerName)) &&
		!(isRegular(filepath.Join(bin, "picoclaw.exe")) && isRegular(filepath.Join(bin, "picoclaw-desktop.exe"))) {
		return "", ""
	}
	return filepath.Join(root, "data"), filepath.Join(root, "cache", "tmp")
}

func isRegular(path string) bool {
	info, err := os.Lstat(path)
	return err == nil && info.Mode().IsRegular()
}

func validMarker(path string) bool {
	if !isRegular(path) {
		return false
	}
	file, err := os.Open(path)
	if err != nil {
		return false
	}
	defer file.Close()
	contents, err := io.ReadAll(io.LimitReader(file, int64(len(MarkerContents)+1)))
	return err == nil && string(contents) == MarkerContents
}
