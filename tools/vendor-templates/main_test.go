package main

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestWriteSnapshotFailedPatchLeavesFilesUntouched(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"A.gitignore", "B.gitignore", "index.txt", "embedded.txt"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("old "+name), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	fetch := func(sha, name string) ([]byte, bool, error) {
		if name == "B" {
			return nil, false, errors.New("patch failed")
		}
		return []byte("new content"), true, nil
	}
	if err := writeSnapshot(dir, "abc", []string{"A", "B"}, []string{"A", "B"}, fetch); err == nil {
		t.Fatal("expected patch failure")
	}
	for _, name := range []string{"A.gitignore", "B.gitignore", "index.txt", "embedded.txt"} {
		got, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil || string(got) != "old "+name {
			t.Errorf("%s = %q, %v; want original content", name, got, err)
		}
	}
}

func TestWriteSnapshotRejectsCollidingBaseNames(t *testing.T) {
	dir := t.TempDir()
	fetch := func(sha, name string) ([]byte, bool, error) {
		return []byte("new content"), false, nil
	}
	paths := []string{"A", "community/A"}
	if err := writeSnapshot(dir, "abc", paths, paths, fetch); err == nil {
		t.Fatal("expected collision error")
	}
	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) != 0 {
		t.Fatalf("destination changed: %v, %v", entries, err)
	}
}
