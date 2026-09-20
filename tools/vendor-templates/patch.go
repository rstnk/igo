package main

import (
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"strings"
)

//go:embed patches
var patchFS embed.FS

// edit replaces one exact occurrence of Old with New.
type edit struct {
	Old string `json:"old"`
	New string `json:"new"`
}

// applyPatches edits content fetched for a core template, using
// patches/<name>.json when one exists for it. It reports whether a patch
// was found and applied.
//
// Each edit's Old must appear in content exactly once; anything else means
// upstream has drifted since the patch was written, and vendoring fails
// rather than applying it somewhere unintended or dropping it silently.
func applyPatches(name string, content []byte) ([]byte, bool, error) {
	raw, err := patchFS.ReadFile("patches/" + name + ".json")
	if errors.Is(err, fs.ErrNotExist) {
		return content, false, nil
	}
	if err != nil {
		return nil, false, fmt.Errorf("reading patch for %s: %w", name, err)
	}

	var edits []edit
	if err := json.Unmarshal(raw, &edits); err != nil {
		return nil, false, fmt.Errorf("parsing patch for %s: %w", name, err)
	}

	text := string(content)
	for _, e := range edits {
		switch n := strings.Count(text, e.Old); n {
		case 1:
			text = strings.Replace(text, e.Old, e.New, 1)
		case 0:
			return nil, false, fmt.Errorf("patch for %s: %q no longer found upstream; update the patch", name, e.Old)
		default:
			return nil, false, fmt.Errorf("patch for %s: %q matches %d times, want exactly 1", name, e.Old, n)
		}
	}
	return []byte(text), true, nil
}
