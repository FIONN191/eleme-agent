package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/runtime"
)

const (
	dashboardWidth       = 1240
	dashboardHeight      = 850
	dashboardMinWidth    = 1040
	dashboardMinHeight   = 700
	islandWidth          = 420
	islandCompactHeight  = 88
	islandExpandedHeight = 252
)

// MonitoringState describes whether the dashboard is actively polling so the
// frontend stays in sync when monitoring starts automatically from MCP.
type MonitoringState struct {
	Active   bool   `json:"active"`
	Interval int    `json:"interval"`
	Note     string `json:"note"`
}

// App exposes desktop controls to the Wails frontend and emits live tracker
// snapshots. The browser automation lives in BrowserManager, shared in spirit
// (same dedicated Chrome profile) with the MCP process.
type App struct {
	ctx     context.Context
	browser *BrowserManager

	startFromMCP   bool
	startAutoTrack bool

	windowMu         sync.Mutex
	windowMode       string
	islandPositioned bool

	monitorMu     sync.Mutex
	monitorCancel context.CancelFunc
	monitorEvery  int
	monitorActive bool
	monitorNote   string
	reopenOrder   atomic.Bool // the user asked for the order page, so open the order at once

	alertMu    sync.Mutex
	watch      orderWatch
	sight      sightWatch
	alertM     int
	pending    *pendingNotification
	notifyInit sync.Once
	notifyErr  error
	notify     func(title, body string) error
}

// alertProblem is shown on the dashboard and the island, because the failed
// notification itself cannot say so.
const alertProblem = "Windows 系统通知发不出去，请留意这里的进度。"

type pendingNotification struct {
	title string
	body  string
	blind bool // about a gap in the tracking, and pointless once that is over
}

func NewApp() *App {
	a := &App{
		browser:      NewBrowserManager(),
		windowMode:   windowModeDashboard,
		monitorEvery: 5,
		monitorNote:  "尚未开启",
	}
	a.notify = a.systemNotification
	if prefs, err := a.browser.prefs.Load(); err == nil {
		a.alertM = prefs.AlertM
		if prefs.WindowMode != "" {
			a.windowMode = normalizeSavedWindowMode(prefs.WindowMode)
		}
	}
	return a
}

func (a *App) startup(ctx context.Context) {
	a.ctx = ctx
}

func (a *App) domReady(ctx context.Context) {
	a.ctx = ctx
	mode := a.GetWindowMode()
	if mode == windowModeIsland {
		a.applyWindowMode(windowModeIsland, false)
	}
	runtime.EventsEmit(a.ctx, "eleme-window-mode", mode)
	if a.startAutoTrack {
		a.ensureMonitoring()
		return
	}
	if a.startFromMCP {
		go a.syncTrackerOnce()
	}
}

func (a *App) onSecondInstanceLaunch(data options.SecondInstanceData) {
	fromMCP, autoTrack, focus, modeOverride := parseDashboardFlags(data.Args)
	if metres, ok := parseAlertDistanceFlag(data.Args); ok {
		_ = a.SetAlertDistance(metres)
	}
	if modeOverride != "" {
		a.SetWindowMode(modeOverride)
	}
	if !fromMCP || focus {
		a.bringToFront()
	}
	if autoTrack {
		a.ensureMonitoring()
		return
	}
	if fromMCP {
		go a.syncTrackerOnce()
	}
}

func (a *App) isIslandMode() bool {
	a.windowMu.Lock()
	defer a.windowMu.Unlock()
	return a.windowMode == windowModeIsland || a.windowMode == windowModeIslandExpanded
}

func (a *App) bringToFront() {
	if a.ctx == nil {
		return
	}
	runtime.WindowUnminimise(a.ctx)
	runtime.WindowShow(a.ctx)
	runtime.Show(a.ctx)
	runtime.WindowSetAlwaysOnTop(a.ctx, true)
	if !a.isIslandMode() {
		runtime.WindowSetAlwaysOnTop(a.ctx, false)
	}
}

// GetWindowMode returns the current UI form factor: "dashboard", "island", or
// "island-expanded".
func (a *App) GetWindowMode() string {
	a.windowMu.Lock()
	defer a.windowMu.Unlock()
	if a.windowMode == "" {
		return windowModeDashboard
	}
	return a.windowMode
}

// SetWindowMode switches between the full desktop dashboard and the always-on-top
// floating Dynamic Island capsule (compact or expanded).
func (a *App) SetWindowMode(mode string) string {
	switch strings.ToLower(strings.TrimSpace(mode)) {
	case windowModeIsland:
		mode = windowModeIsland
	case windowModeIslandExpanded:
		mode = windowModeIslandExpanded
	default:
		mode = windowModeDashboard
	}
	a.applyWindowMode(mode, true)
	return mode
}

func (a *App) applyWindowMode(mode string, persist bool) {
	a.windowMu.Lock()
	prev := a.windowMode
	a.windowMode = mode
	alreadyPositioned := a.islandPositioned
	a.windowMu.Unlock()

	if persist && a.browser != nil && a.browser.prefs != nil {
		_ = a.browser.prefs.SaveWindowMode(mode)
	}
	if a.ctx == nil {
		return
	}

	switch mode {
	case windowModeIsland, windowModeIslandExpanded:
		height := islandCompactHeight
		if mode == windowModeIslandExpanded {
			height = islandExpandedHeight
		}
		if runtime.WindowIsMaximised(a.ctx) {
			runtime.WindowUnmaximise(a.ctx)
		}
		runtime.WindowSetMinSize(a.ctx, 0, 0)
		runtime.WindowSetMaxSize(a.ctx, 0, 0)
		runtime.WindowSetSize(a.ctx, islandWidth, height)
		wasIsland := prev == windowModeIsland || prev == windowModeIslandExpanded
		if !wasIsland || !alreadyPositioned {
			a.positionIslandTopCenter()
			a.windowMu.Lock()
			a.islandPositioned = true
			a.windowMu.Unlock()
		}
		runtime.WindowSetAlwaysOnTop(a.ctx, true)
	default:
		runtime.WindowSetAlwaysOnTop(a.ctx, false)
		runtime.WindowSetMinSize(a.ctx, dashboardMinWidth, dashboardMinHeight)
		runtime.WindowSetMaxSize(a.ctx, 0, 0)
		runtime.WindowSetSize(a.ctx, dashboardWidth, dashboardHeight)
		runtime.WindowCenter(a.ctx)
	}
	runtime.EventsEmit(a.ctx, "eleme-window-mode", mode)
}

func (a *App) positionIslandTopCenter() {
	if a.ctx == nil {
		return
	}
	screens, err := runtime.ScreenGetAll(a.ctx)
	if err != nil || len(screens) == 0 {
		runtime.WindowSetPosition(a.ctx, 420, 14)
		return
	}
	chosen := screens[0]
	for _, s := range screens {
		if s.IsCurrent {
			chosen = s
			break
		}
		if s.IsPrimary {
			chosen = s
		}
	}
	x, y := islandTopCenterPos(chosen)
	runtime.WindowSetPosition(a.ctx, x, y)
}

// islandTopCenterPos computes physical monitor-relative coordinates for the
// Dynamic Island at the top-center of a screen across arbitrary DPI scales.
func islandTopCenterPos(screen runtime.Screen) (int, int) {
	physW := screen.PhysicalSize.Width
	if physW <= 0 {
		physW = screen.Width
	}
	scale := 1.0
	if screen.Size.Width > 0 && physW > 0 {
		scale = float64(physW) / float64(screen.Size.Width)
	}
	physIslandW := int(float64(islandWidth) * scale)
	x := (physW - physIslandW) / 2
	if x < 0 {
		x = 0
	}
	y := int(12 * scale)
	return x, y
}

// MinimizeWindow minimizes the frameless desktop window.
func (a *App) MinimizeWindow() {
	if a.ctx != nil {
		runtime.WindowMinimise(a.ctx)
	}
}

// CloseWindow exits the desktop dashboard cleanly.
func (a *App) CloseWindow() {
	if a.ctx != nil {
		runtime.Quit(a.ctx)
	}
}

func (a *App) ensureMonitoring() {
	a.monitorMu.Lock()
	active := a.monitorActive
	every := a.monitorEvery
	a.monitorMu.Unlock()
	if active {
		return
	}
	if every < 3 {
		every = 5
	}
	a.StartMonitoring(every)
}

func (a *App) syncTrackerOnce() {
	if a.ctx == nil {
		return
	}
	ctx, cancel := context.WithTimeout(a.ctx, 8*time.Second)
	defer cancel()
	if tracker, err := a.browser.TrackerExisting(ctx); err == nil && a.ctx.Err() == nil {
		runtime.EventsEmit(a.ctx, "eleme-tracker", tracker)
	}
}

// GetMonitoringState returns the current live-tracking state for frontend sync.
func (a *App) GetMonitoringState() MonitoringState {
	a.monitorMu.Lock()
	defer a.monitorMu.Unlock()
	return MonitoringState{
		Active:   a.monitorActive,
		Interval: a.monitorEvery,
		Note:     a.monitorNote,
	}
}

func (a *App) shutdown(_ context.Context) {
	a.StopMonitoring()
	a.browser.Close()
}

// OpenEleme starts or attaches to the dedicated visible Chrome profile and
// opens the public Ele.me page. The user completes sign-in in that window.
func (a *App) OpenEleme() (*Tracker, error) {
	if err := a.browser.OpenEleme(a.ctx); err != nil {
		return nil, err
	}
	return a.browser.Tracker(a.ctx)
}

func (a *App) OpenOrders() (*Tracker, error) {
	if err := a.browser.OpenOrders(a.ctx); err != nil {
		return nil, err
	}
	a.reopenOrder.Store(true)
	return a.browser.Tracker(a.ctx)
}

func (a *App) GetTracker() (*Tracker, error) {
	if a.ctx == nil {
		return nil, fmt.Errorf("应用尚未就绪")
	}
	return a.browser.Tracker(a.ctx)
}

// GetSavedAddress returns only the locally remembered address label + opaque
// ID. It is available before Chrome starts and never touches the network.
func (a *App) GetSavedAddress() (*SavedAddress, error) {
	return a.browser.SavedAddressPreference(), nil
}

// GetAlertDistance returns how close the rider must be, in metres, for the extra
// notification; 0 means only the end of the order is announced.
func (a *App) GetAlertDistance() int {
	a.alertMu.Lock()
	defer a.alertMu.Unlock()
	return a.alertM
}

// SetAlertDistance changes and remembers that distance.
func (a *App) SetAlertDistance(metres int) error {
	if metres < 0 || metres > 5000 {
		return fmt.Errorf("提醒距离应在 0 到 5000 米之间")
	}
	a.alertMu.Lock()
	defer a.alertMu.Unlock()
	if err := a.browser.prefs.SaveAlertDistance(metres); err != nil {
		return err
	}
	a.alertM = metres
	return nil
}

// alert shows a system notification when a reading brings news worth it.
func (a *App) alert(tracker *Tracker) {
	a.alertMu.Lock()
	defer a.alertMu.Unlock()
	if a.notifyErr != nil {
		tracker.AlertProblem = alertProblem
	}
	if a.pending != nil && a.pending.blind && tracker.Order != nil && !tracker.Stale {
		a.pending = nil
	}
	if a.pending != nil {
		if err := a.notify(a.pending.title, a.pending.body); err != nil {
			tracker.AlertProblem = alertProblem
			return
		}
		a.pending = nil
	}
	event, next := a.watch.preview(tracker, a.alertM)
	a.watch = next
	blind := a.sight.step(next.active, tracker, time.Now())
	var news pendingNotification
	switch {
	case event != "":
		news.title, news.body = alertText(event, tracker.Order)
	case blind:
		news.title, news.body = blindText(tracker)
		news.blind = true
	default:
		return
	}
	if err := a.notify(news.title, news.body); err != nil {
		a.pending = &news
		tracker.AlertProblem = alertProblem
	}
}

func (a *App) systemNotification(title, body string) error {
	if a.notifyErr != nil {
		return a.notifyErr
	}
	return runtime.SendNotification(a.ctx, runtime.NotificationOptions{ID: "eleme-order", Title: title, Body: body})
}

// GetSnapshot is kept as a compatibility alias for earlier frontends.
func (a *App) GetSnapshot() (*Tracker, error) {
	return a.GetTracker()
}

// StartMonitoring polls the rendered page and emits snapshots to the UI.
// It never calls private APIs or mutates the order.
func (a *App) StartMonitoring(intervalSeconds int) string {
	if a.ctx == nil {
		return "应用尚未就绪"
	}
	if intervalSeconds < 3 {
		intervalSeconds = 3
	}
	if intervalSeconds > 300 {
		intervalSeconds = 300
	}

	a.alertMu.Lock()
	a.sight = sightWatch{} // time spent paused is not a gap
	a.alertMu.Unlock()

	a.notifyInit.Do(func() { a.notifyErr = runtime.InitializeNotifications(a.ctx) })

	note := fmt.Sprintf("实时追踪已开启 · 每 %d 秒读取一次", intervalSeconds)
	if a.notifyErr != nil {
		note += " · 系统通知不可用"
	}

	a.monitorMu.Lock()
	if a.monitorCancel != nil {
		a.monitorCancel()
	}
	ctx, cancel := context.WithCancel(a.ctx)
	a.monitorCancel = cancel
	a.monitorEvery = intervalSeconds
	a.monitorActive = true
	a.monitorNote = note
	a.monitorMu.Unlock()

	runtime.EventsEmit(a.ctx, "eleme-monitoring", MonitoringState{
		Active:   true,
		Interval: intervalSeconds,
		Note:     note,
	})

	go func() {
		ticker := time.NewTicker(time.Duration(intervalSeconds) * time.Second)
		defer ticker.Stop()
		// Pressing the button may open the browser. After that a missing window
		// means the user closed it, so it is reported and not reopened.
		launch := true
		var focus orderFocus
		for {
			if a.reopenOrder.Swap(false) {
				focus = orderFocus{}
			}
			tracker := a.pollTracker(ctx, launch, &focus)
			launch = false
			if ctx.Err() == nil {
				a.alert(tracker)
				runtime.EventsEmit(a.ctx, "eleme-tracker", tracker)
			}
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
			}
		}
	}()

	return note
}

// pollTracker takes one reading for the dashboard. Failures are returned as a
// tracker too, so the dashboard can show them.
func (a *App) pollTracker(ctx context.Context, launch bool, focus *orderFocus) *Tracker {
	err := a.browser.attach(ctx, launch)
	if err == nil {
		err = a.browser.keepOrderOpen(ctx, focus)
	}
	var tracker *Tracker
	if err == nil {
		tracker, err = a.browser.LiveTrackerExisting(ctx)
	}
	if err == nil {
		return tracker
	}
	failed := &Tracker{
		PageKind:  "error",
		PageLabel: "暂时无法读取",
		Notice:    "没有连接到独立浏览器窗口。点击“打开饿了么”重新连接。",
		Error:     err.Error(),
		UpdatedAt: nowRFC3339(),

		SavedAddress: a.browser.SavedAddressPreference(),
	}
	var actionErr *ActionError
	if errors.As(err, &actionErr) {
		failed.Notice = actionErr.Message
	}
	return failed
}

func (a *App) StopMonitoring() string {
	a.monitorMu.Lock()
	if a.monitorCancel != nil {
		a.monitorCancel()
		a.monitorCancel = nil
	}
	a.monitorActive = false
	a.monitorNote = "已暂停实时追踪"
	every := a.monitorEvery
	a.monitorMu.Unlock()
	if a.ctx != nil {
		runtime.EventsEmit(a.ctx, "eleme-monitoring", MonitoringState{
			Active:   false,
			Interval: every,
			Note:     "已暂停实时追踪",
		})
	}
	return "已暂停实时追踪"
}

func (a *App) GetMCPCommand() string {
	exe, err := os.Executable()
	if err != nil || exe == "" {
		return "eleme-agent.exe --mcp"
	}
	return fmt.Sprintf("\"%s\" --mcp", exe)
}
