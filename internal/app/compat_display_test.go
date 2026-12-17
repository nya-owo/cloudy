package app

import (
	"image/png"
	"os"
	"runtime"
	"testing"

	"github.com/egoist/mygo/ui"
)

// 兼容显示模式 asks the framework for the bitblt presentation that got
// round the drivers of #306, which took setting an environment variable
// by hand before; off, or set by the listener already, it is left alone.
func TestCompatDisplaySetsTheFrameworkEnv(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("Windows only")
	}
	t.Setenv(compatDisplayEnv, "")
	os.Unsetenv(compatDisplayEnv)
	applyCompatDisplay(settings{})
	if _, set := os.LookupEnv(compatDisplayEnv); set {
		t.Fatal("off, it set the environment")
	}
	applyCompatDisplay(settings{CompatDisplay: true})
	if v := os.Getenv(compatDisplayEnv); v != "1" {
		t.Fatalf("on, %s is %q", compatDisplayEnv, v)
	}
	os.Setenv(compatDisplayEnv, "0")
	applyCompatDisplay(settings{CompatDisplay: true})
	if v := os.Getenv(compatDisplayEnv); v != "0" {
		t.Fatalf("it overrode the listener's own %q", v)
	}
}

// The switch is under 系统 › 显示, on Windows, and turns the setting on.
func TestCompatDisplaySwitch(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("Windows only")
	}
	a := newTestApp()
	a.settings = defaultSettings()
	a.settingsView.tab = settingsSystem
	tt := ui.NewTester(a.settingsBody, 640, 3000)
	tt.Frame()
	if !tt.HasText("兼容显示模式") {
		t.Fatal("no 兼容显示模式 under 系统")
	}
	if err := clickSwitch(tt, "兼容显示模式"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !a.settings.CompatDisplay {
		t.Fatal("the switch left it off")
	}
	if dir := os.Getenv("COMPAT_SHOT"); dir != "" {
		if f, err := os.Create(dir); err == nil {
			png.Encode(f, tt.Image())
			f.Close()
		}
	}
}
