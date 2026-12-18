// Package cache stores templates fetched from GitHub so repeat runs work
// offline. Each template is written under its upstream path with a sidecar
// .json recording where it came from and when, which is what a future
// staleness warning would read.
package cache

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/rstnk/igo/internal/fileutil"
)

// ErrMiss means the entry is not cached.
var ErrMiss = errors.New("not cached")

// Entry is the metadata stored beside a cached template.
type Entry struct {
	// Path is the upstream template path, suffix stripped (e.g. "Global/Vim").
	Path string `json:"path"`
	// URL is where the content was fetched from.
	URL string `json:"url"`
	// FetchedAt is when the fetch completed.
	FetchedAt time.Time `json:"fetched_at"`
}

// Cache is a directory of fetched templates. The zero value is not usable;
// build one with New.
type Cache struct {
	dir string
}

// New returns a cache rooted at dir. An empty dir uses DefaultDir.
func New(dir string) (*Cache, error) {
	if dir == "" {
		var err error
		if dir, err = DefaultDir(); err != nil {
			return nil, err
		}
	}
	return &Cache{dir: dir}, nil
}

// DefaultDir is $XDG_CACHE_HOME/igo when that variable is set, and the
// platform's own cache location otherwise.
func DefaultDir() (string, error) {
	xdg := os.Getenv("XDG_CACHE_HOME")
	if xdg != "" && filepath.IsAbs(xdg) {
		return filepath.Join(xdg, "igo"), nil
	}
	// On Unix, UserCacheDir also reads XDG_CACHE_HOME. Ignore a relative
	// value without modifying the process environment.
	if xdg != "" {
		switch runtime.GOOS {
		case "darwin", "ios", "windows", "plan9":
			// These platforms have different cache directory conventions.
		default:
			home, err := os.UserHomeDir()
			if err != nil {
				return "", fmt.Errorf("locating cache directory: %w", err)
			}
			return filepath.Join(home, ".cache", "igo"), nil
		}
	}
	base, err := os.UserCacheDir()
	if err != nil {
		return "", fmt.Errorf("locating cache directory: %w", err)
	}
	return filepath.Join(base, "igo"), nil
}

// Dir returns the cache root.
func (c *Cache) Dir() string { return c.dir }

const (
	ext      = ".gitignore"
	metaExt  = ".json"
	indexTxt = "index.txt"
)

// Get returns the cached content and metadata for an upstream template
// path, or ErrMiss if it is absent.
func (c *Cache) Get(path string) ([]byte, Entry, error) {
	file, err := c.templatePath(path)
	if err != nil {
		return nil, Entry{}, err
	}
	content, err := os.ReadFile(file)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, Entry{}, ErrMiss
	}
	if err != nil {
		return nil, Entry{}, fmt.Errorf("reading cached %s: %w", path, err)
	}

	// A readable template with unreadable metadata is still usable; the
	// content is what generation needs.
	return content, readEntry(file, path), nil
}

// readEntry treats metadata as advisory. The path on disk is authoritative.
func readEntry(file, path string) Entry {
	var entry Entry
	if raw, err := os.ReadFile(file + metaExt); err == nil {
		if err := json.Unmarshal(raw, &entry); err != nil {
			entry = Entry{}
		}
	}
	entry.Path = path
	return entry
}

// Put stores content for an upstream template path along with its metadata.
func (c *Cache) Put(path string, content []byte, entry Entry) error {
	file, err := c.templatePath(path)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
		return fmt.Errorf("creating cache directory: %w", err)
	}
	if err := fileutil.WriteAtomic(file, content, 0o644, true); err != nil {
		return err
	}

	entry.Path = path
	meta, err := json.MarshalIndent(entry, "", "  ")
	if err != nil {
		return fmt.Errorf("encoding metadata for %s: %w", path, err)
	}
	return fileutil.WriteAtomic(file+metaExt, append(meta, '\n'), 0o644, true)
}

// Index returns the cached copy of the upstream template list, or ErrMiss
// if the cache has never been refreshed.
func (c *Cache) Index() ([]string, error) {
	raw, err := os.ReadFile(filepath.Join(c.dir, indexTxt))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, ErrMiss
	}
	if err != nil {
		return nil, fmt.Errorf("reading cached index: %w", err)
	}
	var paths []string
	for line := range strings.Lines(string(raw)) {
		if line = strings.TrimSpace(line); line != "" && !strings.HasPrefix(line, "#") {
			paths = append(paths, line)
		}
	}
	if len(paths) == 0 {
		return nil, ErrMiss
	}
	return paths, nil
}

// PutIndex replaces the cached upstream template list.
func (c *Cache) PutIndex(paths []string, source string) error {
	if err := os.MkdirAll(c.dir, 0o755); err != nil {
		return fmt.Errorf("creating cache directory: %w", err)
	}
	var b strings.Builder
	fmt.Fprintf(&b, "# %s\n", source)
	fmt.Fprintf(&b, "# refreshed %s\n", time.Now().UTC().Format(time.RFC3339))
	for _, p := range paths {
		b.WriteString(p)
		b.WriteByte('\n')
	}
	return fileutil.WriteAtomic(filepath.Join(c.dir, indexTxt), []byte(b.String()), 0o644, true)
}

// Entries lists actual cached templates, even if their sidecars are missing
// or unreadable. Orphan metadata files do not count as cached content.
func (c *Cache) Entries() ([]Entry, error) {
	var entries []Entry
	err := filepath.WalkDir(c.dir, func(file string, d fs.DirEntry, err error) error {
		if err != nil {
			if file == c.dir && errors.Is(err, fs.ErrNotExist) {
				return nil
			}
			return err
		}
		if !d.Type().IsRegular() || !strings.HasSuffix(file, ext) {
			return nil
		}
		rel, err := filepath.Rel(c.dir, file)
		if err != nil {
			return err
		}
		path := strings.TrimSuffix(filepath.ToSlash(rel), ext)
		entries = append(entries, readEntry(file, path))
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("scanning cache: %w", err)
	}
	return entries, nil
}

// Remove deletes a cached template and its metadata. Absent entries are
// not an error.
func (c *Cache) Remove(path string) error {
	file, err := c.templatePath(path)
	if err != nil {
		return err
	}
	for _, f := range []string{file, file + metaExt} {
		if err := os.Remove(f); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return fmt.Errorf("removing cached %s: %w", path, err)
		}
	}
	return nil
}

// Clear removes every cached template and the cached index.
func (c *Cache) Clear() error {
	if err := os.RemoveAll(c.dir); err != nil {
		return fmt.Errorf("clearing cache: %w", err)
	}
	return nil
}

// templatePath maps an upstream path to a file inside the cache, refusing
// anything that would escape the cache root.
func (c *Cache) templatePath(path string) (string, error) {
	local, err := filepath.Localize(path)
	if err != nil || path == "." {
		return "", fmt.Errorf("invalid template path %q", path)
	}
	return filepath.Join(c.dir, local+ext), nil
}
