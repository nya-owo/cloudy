package app

import (
	"slices"
	"testing"
)

// The taskbar of a Windows 11 screen 2560 pixels wide at 150%, centered,
// as UI Automation told of it (26300): the widgets at its left, Start and
// the apps' buttons in the middle, the tray at its right, and what holds
// them, which takes no room.
var tbCentered = []tbPart{
	{id: "TaskbarFrame", class: "Taskbar.TaskbarFrameAutomationPeer", r: tbRect{0, 1368, 2560, 1440}},
	{id: "WidgetsButton", class: "ToggleButton", r: tbRect{9, 1368, 237, 1440}},
	{id: "StartButton", class: "ToggleButton", r: tbRect{751, 1368, 819, 1440}},
	{id: "SearchButton", class: "ToggleButton", r: tbRect{819, 1368, 885, 1440}},
	{id: "TaskViewButton", class: "ToggleButton", r: tbRect{885, 1368, 951, 1440}},
	{class: "Taskbar.TaskListButtonAutomationPeer", r: tbRect{951, 1368, 1017, 1440}},
	{class: "Taskbar.TaskListButtonAutomationPeer", r: tbRect{1743, 1368, 1809, 1440}},
	{id: "SystemTrayIcon", class: "SystemTray.NormalButton", r: tbRect{2127, 1368, 2193, 1440}},
	{class: "Windows.UI.Input.InputSite.WindowClass", r: tbRect{0, 1368, 1706, 1440}},
}

var tbBar1440 = tbRect{0, 1368, 2560, 1440}

// tbFound is what find finds of a taskbar at 150%.
func tbFound(own tbRect, parts []tbPart, others ...tbRect) tbLayout {
	l := tbLayout{bar: tbBar1440, dpi: 144}
	l.find(own, tbRect{2128, 1368, 2560, 1440}, parts, others)
	return l
}

func TestTaskbarRoomsCentered(t *testing.T) {
	l := tbFound(tbRect{}, tbCentered)
	if !l.ok {
		t.Fatal("no room found on Windows 11's taskbar")
	}
	left, right := tbRect{249, 1368, 739, 1440}, tbRect{1821, 1368, 2115, 1440}
	if l.left != left {
		t.Errorf("left room = %v, want %v: between the widgets and Start", l.left, left)
	}
	if l.right != right {
		t.Errorf("right room = %v, want %v: between the apps and the tray", l.right, right)
	}
	if room, isLeft := l.roomFor(""); !isLeft || room != left {
		t.Errorf("auto picked %v (left %v), want the left room of a centered taskbar", room, isLeft)
	}
	if room, isLeft := l.roomFor("right"); isLeft || room != right {
		t.Errorf("right picked %v (left %v)", room, isLeft)
	}
}

// With Start kept in the corner and the apps centered, as Windhawk does, the
// left room is the one between them: the lyrics were gone from the left (#776).
func TestTaskbarRoomsStartInTheCorner(t *testing.T) {
	parts := []tbPart{
		{id: "StartButton", class: "ToggleButton", r: tbRect{9, 1368, 77, 1440}},
		{id: "TaskViewButton", class: "ToggleButton", r: tbRect{77, 1368, 143, 1440}},
		{class: "Taskbar.TaskListButtonAutomationPeer", r: tbRect{1050, 1368, 1710, 1440}},
		{id: "SystemTrayIcon", class: "SystemTray.NormalButton", r: tbRect{2127, 1368, 2560, 1440}},
	}
	l := tbFound(tbRect{}, parts)
	want := []tbRect{{155, 1368, 1038, 1440}, {1722, 1368, 2115, 1440}}
	if !slices.Equal(l.gaps, want) || l.left != want[0] || l.right != want[1] {
		t.Errorf("found %v, left %v, right %v, want %v", l.gaps, l.left, l.right, want)
	}
}

// Along the left, the taskbar has room by the tray alone, wherever it was
// asked for: the lyrics go there rather than nowhere.
func TestTaskbarRoomsAlignedLeft(t *testing.T) {
	parts := []tbPart{
		{id: "StartButton", class: "ToggleButton", r: tbRect{0, 1368, 68, 1440}},
		{class: "Taskbar.TaskListButtonAutomationPeer", r: tbRect{68, 1368, 1200, 1440}},
		{id: "SystemTrayIcon", class: "SystemTray.NormalButton", r: tbRect{2127, 1368, 2560, 1440}},
	}
	l := tbFound(tbRect{}, parts)
	for _, side := range []string{"", "left", "right"} {
		if room, left := l.roomFor(side); left || room != (tbRect{1212, 1368, 2115, 1440}) {
			t.Errorf("%q picked %v (left %v), want the room by the tray", side, room, left)
		}
	}
}

// What another app has put in the taskbar takes room, though its name says
// nothing of a button; one over all of the taskbar is its backdrop.
func TestTaskbarRoomsLeaveOtherAppsAlone(t *testing.T) {
	l := tbFound(tbRect{}, tbCentered, tbBar1440, tbRect{249, 1368, 400, 1440})
	if want := (tbRect{412, 1368, 739, 1440}); l.left != want {
		t.Errorf("left room = %v by another app's window, want %v", l.left, want)
	}
	if l.right.w() == 0 {
		t.Error("a backdrop over the taskbar took all its room")
	}
}

// The lyrics' own window, and its buttons, are in the taskbar's tree too:
// they take no room, or the lyrics would push themselves away. An app's
// button that comes in under them does.
func TestTaskbarRoomsLeaveOwnOut(t *testing.T) {
	own := tbRect{249, 1368, 739, 1440}
	parts := append(append([]tbPart{}, tbCentered...), tbPart{class: "MyGoWindow", r: own}, tbPart{r: tbRect{690, 1376, 732, 1418}})
	if l, want := tbFound(own, parts), (tbRect{249, 1368, 739, 1440}); l.left != want {
		t.Errorf("left room = %v with the lyrics' buttons in it, want %v", l.left, want)
	}
	parts = append(parts, tbPart{class: "Taskbar.TaskListButtonAutomationPeer", r: tbRect{673, 1368, 739, 1440}})
	if l, want := tbFound(own, parts), (tbRect{249, 1368, 661, 1440}); l.left != want {
		t.Errorf("left room = %v with an app's button come under the lyrics, want %v", l.left, want)
	}
}

// A taskbar without Windows 11's names, as Windows 10's: by the tray,
// after the apps' buttons.
func TestTaskbarRoomsByTray(t *testing.T) {
	parts := []tbPart{
		{class: "MSTaskListWClass", r: tbRect{48, 1040, 1700, 1080}},
		{class: "Start", r: tbRect{0, 1040, 48, 1080}},
		{r: tbRect{48, 1040, 108, 1080}},
		{r: tbRect{108, 1040, 168, 1080}},
	}
	l := tbLayout{bar: tbRect{0, 1040, 1920, 1080}, dpi: 96}
	l.find(tbRect{}, tbRect{1700, 1040, 1920, 1080}, parts, nil)
	if !l.ok || l.left != (tbRect{}) {
		t.Fatalf("ok %v, left %v: want the tray's side alone", l.ok, l.left)
	}
	if want := (tbRect{176, 1040, 1692, 1080}); l.right != want {
		t.Errorf("right room = %v, want %v", l.right, want)
	}
	other := tbLayout{bar: l.bar, dpi: 96}
	other.find(tbRect{}, tbRect{1700, 1040, 1920, 1080}, parts, []tbRect{{1500, 1040, 1700, 1080}})
	if want := (tbRect{176, 1040, 1492, 1080}); other.right != want {
		t.Errorf("right room = %v by another app's window, want %v", other.right, want)
	}
}
