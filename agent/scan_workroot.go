package agent

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
)

// workRoot is the run's working directory opened as an os.Root. dir is the path
// the model knows it by: absolute paths inside it are accepted and outputs use
// it. This is the minimal confinement subset ingest_scan_output needs, lifted
// verbatim from upstream agent/filetools.go.
type workRoot struct {
	*os.Root
	dir string
}

var (
	errOutsideWorkDir = errors.New("outside the working directory")
	errNotRegular     = errors.New("not a regular file")
	errHardLinked     = errors.New("the file has other hard links, which can lead outside the working directory")
)

// rel maps a model-supplied path to a path relative to the root. Empty means the
// working directory itself. An absolute path must lie inside the working directory;
// ".." leading out of it is refused here, and os.Root refuses any symlink that does.
func (w *workRoot) rel(p string) (string, error) {
	if strings.ContainsRune(p, 0) {
		return "", errOutsideWorkDir
	}
	if p == "" {
		return ".", nil
	}
	if filepath.IsAbs(p) {
		r, err := filepath.Rel(w.dir, filepath.Clean(p))
		if err != nil {
			return "", errOutsideWorkDir
		}
		p = r
	}
	p = filepath.Clean(p)
	if !filepath.IsLocal(p) {
		return "", errOutsideWorkDir
	}
	return p, nil
}

func checkOpened(f *os.File) error {
	fi, err := f.Stat()
	switch {
	case err != nil:
		return err
	case !fi.Mode().IsRegular():
		return errNotRegular
	case extraHardLinks(fi):
		return errHardLinked
	}
	return nil
}
