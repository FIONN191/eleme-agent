package main

import (
	"errors"
	"io"
	"os"
	"os/exec"
	"slices"
	"strings"
	"sync"
	"time"
)

const (
	dashboardFlagFromMCP   = "--from-mcp"
	dashboardFlagAutoTrack = "--auto-track"
	dashboardFlagFocus     = "--focus"
	dashboardUniqueID      = "com.eleme-agent.dashboard.v1"
	dashboardDisabledEnv   = "ELEME_AGENT_NO_DASHBOARD"
)

func envTruthy(value string) bool {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "1", "true", "yes", "on":
		return true
	default:
		return false
	}
}

func parseDashboardFlags(args []string) (fromMCP, autoTrack, focus bool) {
	return slices.Contains(args, dashboardFlagFromMCP),
		slices.Contains(args, dashboardFlagAutoTrack),
		slices.Contains(args, dashboardFlagFocus)
}

// dashboardLauncher spawns the desktop dashboard on demand when an MCP agent
// begins ordering or tracking. Wails's SingleInstanceLock guarantees that at
// most one desktop window ever exists; when one is already open, the spawned
// helper forwards its flags to the running window and exits immediately.
type dashboardLauncher struct {
	mu          sync.Mutex
	disabled    bool
	startedOnce bool
	lastLaunch  time.Time
	lastTrack   bool
	cooldown    time.Duration
	now         func() time.Time
	start       func(args []string) error
}

func newDashboardLauncher(disabled bool) *dashboardLauncher {
	return &dashboardLauncher{
		disabled: disabled || envTruthy(os.Getenv(dashboardDisabledEnv)),
		cooldown: 3 * time.Second,
		now:      time.Now,
		start:    startDashboardProcess,
	}
}

func startDashboardProcess(args []string) error {
	exe, err := os.Executable()
	if err != nil || exe == "" {
		return errors.New("无法定位当前 eleme-agent 可执行文件")
	}
	cmd := exec.Command(exe, args...)
	// Keep stdio detached from the MCP JSON-RPC pipes.
	cmd.Stdin = nil
	cmd.Stdout = io.Discard
	cmd.Stderr = io.Discard
	if err := cmd.Start(); err != nil {
		return err
	}
	go func() { _ = cmd.Wait() }()
	return nil
}

// Ensure launches (or notifies) the single-instance desktop dashboard for
// explicit ordering / order-list actions. Rapid calls within cooldown are
// coalesced unless autoTrack is being upgraded from false to true.
func (d *dashboardLauncher) Ensure(autoTrack bool) bool {
	if d == nil {
		return false
	}
	d.mu.Lock()
	if d.disabled {
		d.mu.Unlock()
		return false
	}
	now := d.now()
	if !d.lastLaunch.IsZero() && now.Sub(d.lastLaunch) < d.cooldown && (!autoTrack || d.lastTrack) {
		d.mu.Unlock()
		return false
	}
	d.startedOnce = true
	d.lastLaunch = now
	d.lastTrack = autoTrack
	start := d.start
	d.mu.Unlock()

	args := []string{dashboardFlagFromMCP}
	if autoTrack {
		args = append(args, dashboardFlagAutoTrack)
	}
	_ = start(args)
	return true
}

// EnsureOnce launches the desktop dashboard at most once per MCP session, so
// background polling or repeated status reads never reopen a window the user
// explicitly closed.
func (d *dashboardLauncher) EnsureOnce(autoTrack bool) bool {
	if d == nil {
		return false
	}
	d.mu.Lock()
	if d.disabled || d.startedOnce {
		d.mu.Unlock()
		return false
	}
	d.startedOnce = true
	d.lastLaunch = d.now()
	d.lastTrack = autoTrack
	start := d.start
	d.mu.Unlock()

	args := []string{dashboardFlagFromMCP}
	if autoTrack {
		args = append(args, dashboardFlagAutoTrack)
	}
	_ = start(args)
	return true
}

// Show explicitly opens the desktop dashboard or brings the existing window to
// the foreground.
func (d *dashboardLauncher) Show(autoTrack bool) error {
	if d == nil {
		return errors.New("桌面看板启动器未初始化")
	}
	d.mu.Lock()
	if d.disabled {
		d.mu.Unlock()
		return &ActionError{Code: "dashboard_disabled", Message: "当前 MCP 进程已通过 --no-dashboard 或 ELEME_AGENT_NO_DASHBOARD 禁用自动打开桌面看板。"}
	}
	d.startedOnce = true
	d.lastLaunch = d.now()
	d.lastTrack = autoTrack
	start := d.start
	d.mu.Unlock()

	args := []string{dashboardFlagFromMCP, dashboardFlagFocus}
	if autoTrack {
		args = append(args, dashboardFlagAutoTrack)
	}
	return start(args)
}
