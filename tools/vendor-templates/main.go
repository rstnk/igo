// Command vendor-templates snapshots github/gitignore into templates/data.
//
// It writes two things: the .gitignore files for igo's embedded core set,
// and index.txt, the full list of template paths upstream offers. The index
// is what lets `igo list` and typo suggestions work without a network call.
// A core file with a patch under patches/ gets that patch reapplied after
// every fetch, so a hand customization survives re-vendoring instead of
// being overwritten by upstream's content; see patches/README.md.
//
// Run it via `go generate ./templates` or `make vendor`.
package main

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/rstnk/igo/internal/fileutil"
)

const (
	treeURL = "https://api.github.com/repos/github/gitignore/git/trees/main?recursive=1"
	rawBase = "https://raw.githubusercontent.com/github/gitignore"
	ext     = ".gitignore"
)

// core lists the upstream paths baked into the binary. Files land in
// templates/data under their base name, so these must not collide.
var core = []string{
	"Go",
	"Python",
	"R",
	"Global/macOS",
	"Global/Linux",
	"Global/Windows",
	"Global/VisualStudioCode",
	"Global/JetBrains",
	"Global/Zed",
}

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "vendor-templates:", err)
		os.Exit(1)
	}
}

func run() error {
	outDir := "data"
	if len(os.Args) > 1 {
		outDir = os.Args[1]
	}
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		return fmt.Errorf("creating %s: %w", outDir, err)
	}

	sha, paths, err := fetchIndex()
	if err != nil {
		return err
	}
	return writeSnapshot(outDir, sha, paths, core, fetchTemplate)
}

// writeSnapshot validates and stages all upstream content before replacing
// any vendored files, so a failed download or patch leaves the snapshot
// untouched. Each individual file replacement is atomic.
func writeSnapshot(outDir, sha string, paths, core []string, fetch func(string, string) ([]byte, bool, error)) error {
	available := make(map[string]bool, len(paths))
	for _, p := range paths {
		available[p] = true
	}
	type template struct {
		path    string
		content []byte
		patched bool
	}
	var staged []template
	names := make(map[string]bool, len(core))
	for _, p := range core {
		if !available[p] {
			return fmt.Errorf("core template %q no longer exists upstream", p)
		}
		base := strings.ToLower(path.Base(p))
		if names[base] {
			return fmt.Errorf("duplicate embedded template base name %q", base)
		}
		names[base] = true
		body, patched, err := fetch(sha, p)
		if err != nil {
			return err
		}
		staged = append(staged, template{path: p, content: body, patched: patched})
	}

	for _, item := range staged {
		dest := filepath.Join(outDir, path.Base(item.path)+ext)
		if err := fileutil.WriteAtomic(dest, item.content, 0o644, true); err != nil {
			return err
		}
		if item.patched {
			fmt.Printf("embedded %s (patched)\n", item.path)
		} else {
			fmt.Printf("embedded %s\n", item.path)
		}
	}

	// Publish the manifest and index after the template files.
	manifest := strings.Join(core, "\n") + "\n"
	if err := fileutil.WriteAtomic(filepath.Join(outDir, "embedded.txt"), []byte(manifest), 0o644, true); err != nil {
		return err
	}
	if err := writeIndex(filepath.Join(outDir, "index.txt"), sha, paths); err != nil {
		return err
	}
	fmt.Printf("index.txt: %d templates at %s\n", len(paths), sha[:min(len(sha), 12)])
	return nil
}

type treeResponse struct {
	SHA  string `json:"sha"`
	Tree []struct {
		Path string `json:"path"`
		Type string `json:"type"`
	} `json:"tree"`
	Truncated bool `json:"truncated"`
}

// fetchIndex returns the commit SHA of upstream main and every template
// path in it, with the .gitignore suffix stripped.
func fetchIndex() (string, []string, error) {
	body, err := get(treeURL)
	if err != nil {
		return "", nil, fmt.Errorf("listing upstream tree: %w", err)
	}
	var tree treeResponse
	if err := json.Unmarshal(body, &tree); err != nil {
		return "", nil, fmt.Errorf("parsing upstream tree: %w", err)
	}
	if tree.Truncated {
		return "", nil, fmt.Errorf("upstream tree response was truncated")
	}

	var paths []string
	for _, entry := range tree.Tree {
		if entry.Type == "blob" && strings.HasSuffix(entry.Path, ext) {
			paths = append(paths, strings.TrimSuffix(entry.Path, ext))
		}
	}
	if len(paths) == 0 {
		return "", nil, fmt.Errorf("upstream tree contained no %s files", ext)
	}
	sort.Strings(paths)
	return tree.SHA, paths, nil
}

func writeIndex(dest, sha string, paths []string) error {
	var b strings.Builder
	fmt.Fprintf(&b, "# github/gitignore @ %s\n", sha)
	fmt.Fprintf(&b, "# vendored %s\n", time.Now().UTC().Format(time.RFC3339))
	for _, p := range paths {
		b.WriteString(p)
		b.WriteByte('\n')
	}
	if err := fileutil.WriteAtomic(dest, []byte(b.String()), 0o644, true); err != nil {
		return fmt.Errorf("writing %s: %w", dest, err)
	}
	return nil
}

// fetchTemplate downloads one template pinned to sha, so a snapshot always
// matches the index it shipped with, then applies that template's patch if
// it has one. It reports whether a patch was applied.
func fetchTemplate(sha, tmplPath string) ([]byte, bool, error) {
	body, err := get(fmt.Sprintf("%s/%s/%s%s", rawBase, sha, tmplPath, ext))
	if err != nil {
		return nil, false, fmt.Errorf("fetching %s: %w", tmplPath, err)
	}
	return applyPatches(path.Base(tmplPath), body)
}

func get(url string) ([]byte, error) {
	client := &http.Client{Timeout: 30 * time.Second}
	resp, err := client.Get(url)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%s: %s", url, resp.Status)
	}
	return io.ReadAll(resp.Body)
}
