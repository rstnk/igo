package fileutil

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestWriteAtomicDoesNotClobberNewDestination(t *testing.T) {
	dest := filepath.Join(t.TempDir(), ".gitignore")
	if err := WriteAtomic(dest, []byte("first"), 0o644, false); err != nil {
		t.Fatal(err)
	}
	if err := WriteAtomic(dest, []byte("second"), 0o644, false); !errors.Is(err, fs.ErrExist) {
		t.Fatalf("expected existing-file error, got %v", err)
	}
	got, err := os.ReadFile(dest)
	if err != nil || string(got) != "first" {
		t.Fatalf("destination = %q, %v", got, err)
	}
}

func TestWriteAtomicPreservesRequestedPermissions(t *testing.T) {
	dest := filepath.Join(t.TempDir(), ".gitignore")
	if err := os.WriteFile(dest, []byte("old"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := WriteAtomic(dest, []byte("new"), 0o600, true); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(dest)
	if err != nil || string(got) != "new" {
		t.Fatalf("destination = %q, %v", got, err)
	}
	info, err := os.Stat(dest)
	if err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "windows" && info.Mode().Perm() != 0o600 {
		t.Errorf("permissions = %o, want 600", info.Mode().Perm())
	}
}
