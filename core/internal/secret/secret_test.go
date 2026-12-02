package secret

import (
	"os"
	"path/filepath"
	"testing"
)

func TestFileIsReadEachTimeTrimmedAndEmptyIsAbsent(t *testing.T) {
	p := filepath.Join(t.TempDir(), "k")
	t.Setenv("TEST_KEY", "")
	t.Setenv("TEST_KEY_FILE", p)
	s := Source{Env: "TEST_KEY"}
	if s.Present() {
		t.Fatal("missing file counts as a key")
	}
	_ = os.WriteFile(p, []byte("  \n"), 0o600)
	if s.Present() {
		t.Fatal("empty file counts as a key")
	}
	_ = os.WriteFile(p, []byte("\n abc-123 \n"), 0o600)
	if s.Get() != "abc-123" {
		t.Fatalf("got %q", s.Get())
	}
	t.Setenv("TEST_KEY", " direct ")
	if s.Get() != "direct" {
		t.Fatal("plain variable should win")
	}
}
