// Package fileutil provides safe file publishing for igo.
package fileutil

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
)

// WriteAtomic writes a complete file beside dest and publishes it only
// after the write and close succeed. When replace is false, publication
// fails if dest already exists, even if it appeared during the write.
// Existing-file callers supply the mode they want to preserve.
func WriteAtomic(dest string, content []byte, mode fs.FileMode, replace bool) error {
	dir, err := os.MkdirTemp(filepath.Dir(dest), ".igo-write-*")
	if err != nil {
		return fmt.Errorf("creating temporary directory for %s: %w", dest, err)
	}
	defer os.RemoveAll(dir)
	tmp := filepath.Join(dir, "content")
	f, err := os.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_EXCL, mode)
	if err != nil {
		return fmt.Errorf("creating temporary file for %s: %w", dest, err)
	}
	if _, err := f.Write(content); err != nil {
		f.Close()
		return fmt.Errorf("writing %s: %w", dest, err)
	}
	if replace {
		if err := f.Chmod(mode); err != nil {
			f.Close()
			return fmt.Errorf("setting permissions for %s: %w", dest, err)
		}
	}
	if err := f.Close(); err != nil {
		return fmt.Errorf("closing %s: %w", dest, err)
	}
	if replace {
		err = os.Rename(tmp, dest)
	} else {
		// A hard link publishes the completed file without replacing a
		// destination created by another process. The temp link is removed
		// by deferred cleanup.
		err = os.Link(tmp, dest)
	}
	if err != nil {
		return fmt.Errorf("publishing %s: %w", dest, err)
	}
	return nil
}
