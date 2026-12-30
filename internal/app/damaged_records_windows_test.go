package app

import (
	"errors"
	"os"
	"testing"

	"golang.org/x/sys/windows"

	"github.com/nya-owo/cloudy/internal/store"
)

// Settings another program holds as Cloudy starts stay as they are: the run
// goes on with the copy, and does not write.
func TestSettingsHeldAreNotWritten(t *testing.T) {
	path := savedSettings(t)
	dest := store.Path(path)
	before, err := os.ReadFile(dest)
	if err != nil {
		t.Fatal(err)
	}
	name, err := windows.UTF16PtrFromString(dest)
	if err != nil {
		t.Fatal(err)
	}
	h, err := windows.CreateFile(name, windows.GENERIC_READ, 0, nil, windows.OPEN_EXISTING, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	s := loadSettingsFrom(path)
	windows.CloseHandle(h)
	if s.Volume != 0.37 || !s.unread {
		t.Fatalf("volume %v, unread %v", s.Volume, s.unread)
	}
	s.Volume = 0.9
	if err := s.save(); !errors.Is(err, store.ErrUnread) {
		t.Fatalf("saved: %v", err)
	}
	if b, _ := os.ReadFile(dest); string(b) != string(before) {
		t.Fatalf("written over: %s", b)
	}
	if s := loadSettingsFrom(path); s.Volume != 0.37 || s.unread {
		t.Fatalf("the next run: volume %v, unread %v", s.Volume, s.unread)
	}
}
