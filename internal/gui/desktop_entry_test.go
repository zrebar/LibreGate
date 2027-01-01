package gui

import (
	"os"
	"strings"
	"testing"
)

// On X11 the window title becomes WM_CLASS; if it differs from StartupWMClass,
// docks show a generic icon and the raw class name.
func TestWindowTitleMatchesDesktopEntry(t *testing.T) {
	data, err := os.ReadFile("../../packaging/linux/" + appID + ".desktop")
	if err != nil {
		t.Fatal(err)
	}
	want := "StartupWMClass=" + windowTitle
	for _, line := range strings.Split(string(data), "\n") {
		if strings.TrimSpace(line) == want {
			return
		}
	}
	t.Errorf("desktop entry has no line %q", want)
}
