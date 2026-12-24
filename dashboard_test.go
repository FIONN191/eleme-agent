package main

import (
	"reflect"
	"testing"
	"time"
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
	if err := d.Show(false); err != nil {
		t.Fatalf("Show failed: %v", err)
	}
	want := [][]string{
		{dashboardFlagFromMCP, dashboardFlagAutoTrack},
		{dashboardFlagFromMCP, dashboardFlagFocus},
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
	if err := d.Show(false); errorCode(err) != "dashboard_disabled" {
		t.Fatalf("Show when disabled: err=%v, want dashboard_disabled", err)
	}
	if called {
		t.Fatal("start should not be called when disabled")
	}
}

func TestParseDashboardFlags(t *testing.T) {
	fromMCP, autoTrack, focus := parseDashboardFlags([]string{"eleme-agent.exe", "--from-mcp", "--auto-track", "--focus"})
	if !fromMCP || !autoTrack || !focus {
		t.Fatalf("got fromMCP=%v autoTrack=%v focus=%v", fromMCP, autoTrack, focus)
	}
	fromMCP, autoTrack, focus = parseDashboardFlags([]string{"eleme-agent.exe"})
	if fromMCP || autoTrack || focus {
		t.Fatalf("expected all false, got %v %v %v", fromMCP, autoTrack, focus)
	}
}
