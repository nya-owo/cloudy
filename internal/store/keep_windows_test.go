package store

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"golang.org/x/sys/windows"
)

// hold opens path for this handle alone, as some scanners and backups do.
func hold(t *testing.T, path string) (release func()) {
	t.Helper()
	name, err := windows.UTF16PtrFromString(path)
	if err != nil {
		t.Fatal(err)
	}
	h, err := windows.CreateFile(name, windows.GENERIC_READ, 0, nil, windows.OPEN_EXISTING, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	return func() { windows.CloseHandle(h) }
}

// A file held a moment by another program is read once it is let go of.
func TestReadWaitsForFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	if err := WriteJSON(path, 7); err != nil {
		t.Fatal(err)
	}
	release := hold(t, path)
	time.AfterFunc(50*time.Millisecond, release)
	var got int
	if err := ReadJSON(path, &got); err != nil || got != 7 {
		t.Fatalf("read %v, %v", got, err)
	}
}

// One held too long is not written over with what was made without it, nor
// is its older copy, until it was read.
func TestUnreadFileIsNotWritten(t *testing.T) {
	dir := t.TempDir()
	Use(dir, Report{Schema: 2, Files: map[string]FileMigration{}})
	t.Cleanup(func() { Use("", Report{}) })
	path := filepath.Join(dir, "history.json")
	if err := Save(path, []int{1, 2}, []int{1}); err != nil {
		t.Fatal(err)
	}
	dest := Path(path)
	if dest == path {
		t.Fatal("not a v2 file")
	}
	release := hold(t, dest)
	var got []int
	err := ReadJSON(dest, &got)
	release()
	if err == nil || errors.Is(err, ErrCorrupt) || errors.Is(err, os.ErrNotExist) {
		t.Fatalf("read a file held: %v", err)
	}
	if err := Save(path, []int{9}, []int{9}); !errors.Is(err, ErrUnread) {
		t.Fatalf("saved: %v", err)
	}
	for p, want := range map[string]string{dest: "[1,2]", path: "[1]"} {
		if b, _ := os.ReadFile(p); string(b) != want {
			t.Errorf("%s holds %s, not %s", p, b, want)
		}
	}
	if err := ReadJSON(dest, &got); err != nil || len(got) != 2 {
		t.Fatalf("read %v, %v", got, err)
	}
	if err := Save(path, []int{1, 2, 3}, []int{1}); err != nil {
		t.Fatal(err)
	}
}
