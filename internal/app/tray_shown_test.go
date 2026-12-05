package app

import "testing"

// Without a tray there is no icon to open the window again, so closing it
// quits. Whether the system took the icon is the framework's to say
// (Tray.Added, nya-owo/mygo#6): asking where it is does not tell an icon the
// system refused from one filed away in Windows 11's overflow area.
func TestTrayShownWithoutTray(t *testing.T) {
	if a := newTestApp(); a.trayShown() {
		t.Error("trayShown with no tray")
	}
}
