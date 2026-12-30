package store

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

// A file that did not parse has a copy beside it before it is written over;
// one that did, or was not there, has none.
func TestBrokenFileIsKept(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "history.json")
	var got []int
	if err := ReadJSON(path, &got); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("missing file: %v", err)
	}
	if err := WriteJSON(path, []int{1, 2}); err != nil {
		t.Fatal(err)
	}
	if err := ReadJSON(path, &got); err != nil {
		t.Fatal(err)
	}
	if err := WriteJSON(path, []int{1, 2, 3}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path + ".bad"); !os.IsNotExist(err) {
		t.Fatalf("a good file set aside: %v", err)
	}
	if err := os.WriteFile(path, []byte("[1, 2, "), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := ReadJSON(path, &got); !errors.Is(err, ErrCorrupt) {
		t.Fatalf("broken file: %v", err)
	}
	for _, v := range [][]int{{4}, {4, 5}} { // the second write leaves the copy alone
		if err := WriteJSON(path, v); err != nil {
			t.Fatal(err)
		}
	}
	if b, err := os.ReadFile(path + ".bad"); err != nil || string(b) != "[1, 2, " {
		t.Fatalf("kept %q, %v", b, err)
	}
}
