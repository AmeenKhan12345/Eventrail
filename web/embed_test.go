package web

import (
	"io/fs"
	"testing"
	"testing/fstest"
)

func TestHasIndex(t *testing.T) {
	if !HasIndex(fstest.MapFS{"index.html": {Data: []byte("<html>")}}) {
		t.Fatal("expected index present")
	}
	if HasIndex(fstest.MapFS{".keep": {Data: []byte("x")}}) {
		t.Fatal("expected index absent")
	}
}

func TestDistOpens(t *testing.T) {
	fsys := Dist()
	entries, err := fs.ReadDir(fsys, ".")
	if err != nil {
		t.Fatalf("ReadDir: %v", err)
	}
	if len(entries) == 0 {
		t.Fatal("embedded dist is empty")
	}
}
