package ledctl

import (
	"os"
	"path/filepath"
	"testing"
)

func TestActivityReaderFollowsReplacement(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "stat")
	if err := os.WriteFile(path, []byte("1\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	old, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	reader := activityReader{file: old, path: path}
	defer reader.close()
	var buf [64]byte
	if got, ok := reader.line(buf[:]); !ok || got != "1" {
		t.Fatalf("original counter = %q, ok = %v", got, ok)
	}

	tmp := filepath.Join(dir, "new")
	if err := os.WriteFile(tmp, []byte("2\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(tmp, path); err != nil {
		t.Fatal(err)
	}
	reader.refresh(path)
	if reader.file != nil {
		t.Fatal("reader retained the replaced descriptor")
	}
	if got, ok := reader.line(buf[:]); !ok || got != "2" {
		t.Fatalf("replacement counter = %q, ok = %v", got, ok)
	}
}
