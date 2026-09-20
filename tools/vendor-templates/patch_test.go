package main

import (
	"strings"
	"testing"
)

func TestApplyPatchesNoFileIsUnchanged(t *testing.T) {
	content, patched, err := applyPatches("NoSuchTemplate", []byte("original\n"))
	if err != nil {
		t.Fatalf("applyPatches: %v", err)
	}
	if patched {
		t.Error("patched = true, want false when there's no patch file")
	}
	if string(content) != "original\n" {
		t.Errorf("content = %q, want it unchanged", content)
	}
}

func TestApplyPatchesGoAppliesBothEdits(t *testing.T) {
	upstream := "# Dependency directories (remove the comment below to include it)\n" +
		"# vendor/\n\n" +
		"# Editor/IDE\n# .idea/\n# .vscode/\n"

	got, patched, err := applyPatches("Go", []byte(upstream))
	if err != nil {
		t.Fatalf("applyPatches: %v", err)
	}
	if !patched {
		t.Error("patched = false, want true")
	}
	want := "# Dependency directory\nvendor/\n\n# Bin directory\nbin/\n"
	if string(got) != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestApplyPatchesFailsWhenUpstreamNoLongerMatches(t *testing.T) {
	_, _, err := applyPatches("Go", []byte("upstream changed everything\n"))
	if err == nil {
		t.Fatal("applyPatches succeeded, want an error when the patched text is gone")
	}
	if !strings.Contains(err.Error(), "no longer found upstream") {
		t.Errorf("error = %q, want it to explain the mismatch", err)
	}
}

func TestApplyPatchesFailsOnMultipleMatches(t *testing.T) {
	// The first edit's target appears once, so it succeeds; the second
	// edit's target appears twice, which should fail instead of guessing.
	dupe := "# Dependency directories (remove the comment below to include it)\n" +
		"# vendor/\n\n" +
		"# Editor/IDE\n# .idea/\n# .vscode/\n\n" +
		"# Editor/IDE\n# .idea/\n# .vscode/\n"
	_, _, err := applyPatches("Go", []byte(dupe))
	if err == nil {
		t.Fatal("applyPatches succeeded, want an error on an ambiguous match")
	}
	if !strings.Contains(err.Error(), "matches 2 times") {
		t.Errorf("error = %q, want it to report the duplicate", err)
	}
}
