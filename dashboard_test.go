package main

import (
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/wailsapp/wails/v2/pkg/runtime"
)

func TestDashboardLauncherCooldownAndUpgrade(t *testing.T) {
	now := time.Date(2026, 1, 2, 12, 0, 0, 0, time.UTC)
	var calls [][]string
	d := &dashboardLauncher{
		cooldown: 3 * time.Second,
		now:      func() time.Time { return now },
		start: func(args []string) error {
			copied := append([]string(nil), args...)
			calls = append(calls, copied)
			return nil
		},
	}

	if !d.Ensure(false) {
		t.Fatal("first Ensure(false) should launch dashboard")
	}
	// Another non-tracking call inside cooldown is coalesced.
	now = now.Add(time.Second)
	if d.Ensure(false) {
		t.Fatal("rapid duplicate Ensure(false) should be coalesced")
	}
	// Upgrading to autoTrack inside cooldown is allowed so live tracking starts.
	if !d.Ensure(true) {
		t.Fatal("Ensure(true) upgrade inside cooldown should run")
	}
	// Duplicate autoTrack inside cooldown is coalesced.
	if d.Ensure(true) {
		t.Fatal("duplicate Ensure(true) inside cooldown should be coalesced")
	}
	// After cooldown expires, explicit Ensure runs again.
	now = now.Add(4 * time.Second)
	if !d.Ensure(true) {
		t.Fatal("Ensure after cooldown should run")
	}
	want := [][]string{
		{dashboardFlagFromMCP},
		{dashboardFlagFromMCP, dashboardFlagAutoTrack},
		{dashboardFlagFromMCP, dashboardFlagAutoTrack},
	}
	if !reflect.DeepEqual(calls, want) {
		t.Fatalf("calls = %v, want %v", calls, want)
	}
}

func TestDashboardLauncherEnsureOnceAndShow(t *testing.T) {
	var calls [][]string
	d := &dashboardLauncher{
		cooldown: 3 * time.Second,
		now:      time.Now,
		start: func(args []string) error {
			calls = append(calls, append([]string(nil), args...))
			return nil
		},
	}

	if !d.EnsureOnce(true) {
		t.Fatal("first EnsureOnce should launch dashboard")
	}
	if d.EnsureOnce(true) {
		t.Fatal("second EnsureOnce must not relaunch a closed dashboard")
	}
	if err := d.Show(false, "island"); err != nil {
		t.Fatalf("Show(island) failed: %v", err)
	}
	if err := d.Show(true, "dashboard"); err != nil {
		t.Fatalf("Show(dashboard) failed: %v", err)
	}
	if err := d.Show(false, "bogus"); errorCode(err) != "invalid_mode" {
		t.Fatalf("Show(bogus) = %v, want invalid_mode", err)
	}
	if err := d.ShowWithAlert(true, "", 500); err != nil {
		t.Fatalf("ShowWithAlert failed: %v", err)
	}
	if err := d.ShowWithAlert(true, "", 5001); errorCode(err) != "invalid_alert_distance" {
		t.Fatalf("ShowWithAlert invalid distance = %v, want invalid_alert_distance", err)
	}
	want := [][]string{
		{dashboardFlagFromMCP, dashboardFlagAutoTrack},
		{dashboardFlagFromMCP, dashboardFlagFocus, dashboardFlagIsland},
		{dashboardFlagFromMCP, dashboardFlagFocus, dashboardFlagAutoTrack, dashboardFlagDashboard},
		{dashboardFlagFromMCP, dashboardFlagFocus, dashboardFlagAutoTrack, dashboardFlagAlert + "500"},
	}
	if !reflect.DeepEqual(calls, want) {
		t.Fatalf("calls = %v, want %v", calls, want)
	}
}

func TestDashboardLauncherDisabled(t *testing.T) {
	t.Setenv(dashboardDisabledEnv, "1")
	called := false
	d := newDashboardLauncher(false)
	d.start = func(args []string) error {
		called = true
		return nil
	}
	if d.Ensure(true) || d.EnsureOnce(true) {
		t.Fatal("disabled launcher must not launch")
	}
	if err := d.Show(false, "island"); errorCode(err) != "dashboard_disabled" {
		t.Fatalf("Show when disabled: err=%v, want dashboard_disabled", err)
	}
	if called {
		t.Fatal("start should not be called when disabled")
	}
}

func TestParseDashboardFlags(t *testing.T) {
	fromMCP, autoTrack, focus, mode := parseDashboardFlags([]string{"eleme-agent.exe", "--from-mcp", "--auto-track", "--focus", "--island"})
	if !fromMCP || !autoTrack || !focus || mode != windowModeIsland {
		t.Fatalf("got fromMCP=%v autoTrack=%v focus=%v mode=%q", fromMCP, autoTrack, focus, mode)
	}
	fromMCP, autoTrack, focus, mode = parseDashboardFlags([]string{"eleme-agent.exe", "--dashboard"})
	if fromMCP || autoTrack || focus || mode != windowModeDashboard {
		t.Fatalf("expected dashboard override, got %v %v %v %q", fromMCP, autoTrack, focus, mode)
	}
	if metres, ok := parseAlertDistanceFlag([]string{"--from-mcp", "--alert-distance=500"}); !ok || metres != 500 {
		t.Fatalf("alert distance flag = %d,%v, want 500,true", metres, ok)
	}
	if _, ok := parseAlertDistanceFlag([]string{"--alert-distance=5001"}); ok {
		t.Fatal("out-of-range alert distance flag should be ignored")
	}
}

func TestWindowModePersistenceAndIslandPosition(t *testing.T) {
	store := NewPreferencesStore(filepath.Join(t.TempDir(), "preferences.json"))
	if err := store.SaveWindowMode("island-expanded"); err != nil {
		t.Fatal(err)
	}
	loaded, err := store.Load()
	if err != nil || loaded.WindowMode != "island" {
		t.Fatalf("loaded window_mode = %q, err=%v, want island", loaded.WindowMode, err)
	}
	if err := store.SaveWindowMode("dashboard"); err != nil {
		t.Fatal(err)
	}
	loaded, err = store.Load()
	if err != nil || loaded.WindowMode != "dashboard" {
		t.Fatalf("loaded window_mode = %q, err=%v, want dashboard", loaded.WindowMode, err)
	}

	// 1920x1080 @ 100% DPI
	var s1 runtime.Screen
	s1.Width, s1.Height = 1920, 1080
	s1.Size.Width, s1.Size.Height = 1920, 1080
	s1.PhysicalSize.Width, s1.PhysicalSize.Height = 1920, 1080
	x1, y1 := islandTopCenterPos(s1)
	if x1 != (1920-islandWidth)/2 || y1 != 12 {
		t.Errorf("100%% DPI pos = (%d,%d), want (%d,12)", x1, y1, (1920-islandWidth)/2)
	}

	// 2880x1800 @ 150% DPI (logical 1920x1200)
	var s2 runtime.Screen
	s2.Width, s2.Height = 2880, 1800
	s2.Size.Width, s2.Size.Height = 1920, 1200
	s2.PhysicalSize.Width, s2.PhysicalSize.Height = 2880, 1800
	x2, y2 := islandTopCenterPos(s2)
	wantX2 := (2880 - int(float64(islandWidth)*1.5)) / 2
	if x2 != wantX2 || y2 != 18 {
		t.Errorf("150%% DPI pos = (%d,%d), want (%d,18)", x2, y2, wantX2)
	}
}
