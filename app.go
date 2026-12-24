package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"sync"
	"time"

	"github.com/wailsapp/wails/v2/pkg/runtime"
)

// App exposes desktop controls to the Wails frontend and emits live tracker
// snapshots. The browser automation lives in BrowserManager, shared in spirit
// (same dedicated Chrome profile) with the MCP process.
type App struct {
	ctx     context.Context
	browser *BrowserManager

	monitorMu     sync.Mutex
	monitorCancel context.CancelFunc
	monitorEvery  int

	alertMu    sync.Mutex
	watch      orderWatch
	alertM     int
	notifyInit sync.Once
	notifyErr  error
	notify     func(title, body string) error
}

func NewApp() *App {
	a := &App{browser: NewBrowserManager()}
	a.notify = a.systemNotification
	if prefs, err := a.browser.prefs.Load(); err == nil {
		a.alertM = prefs.AlertM
	}
	return a
}

func (a *App) startup(ctx context.Context) {
	a.ctx = ctx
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
	event := a.watch.step(tracker, a.alertM)
	if event == "" {
		return
	}
	if err := a.notify(alertText(event, tracker.Order)); err != nil {
		tracker.Notice = "系统通知没有发出：" + err.Error()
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
	if intervalSeconds < 3 {
		intervalSeconds = 3
	}
	if intervalSeconds > 300 {
		intervalSeconds = 300
	}

	a.notifyInit.Do(func() { a.notifyErr = runtime.InitializeNotifications(a.ctx) })

	a.monitorMu.Lock()
	if a.monitorCancel != nil {
		a.monitorCancel()
	}
	ctx, cancel := context.WithCancel(a.ctx)
	a.monitorCancel = cancel
	a.monitorEvery = intervalSeconds
	a.monitorMu.Unlock()

	go func() {
		ticker := time.NewTicker(time.Duration(intervalSeconds) * time.Second)
		defer ticker.Stop()
		// Pressing the button may open the browser. After that a missing window
		// means the user closed it, so it is reported and not reopened.
		launch, prefocused := true, false
		for {
			tracker := a.pollTracker(ctx, launch, &prefocused)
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

	note := fmt.Sprintf("实时追踪已开启 · 每 %d 秒读取一次", intervalSeconds)
	if a.notifyErr != nil {
		note += " · 系统通知不可用"
	}
	return note
}

// pollTracker takes one reading for the dashboard. Failures are returned as a
// tracker too, so the dashboard can show them.
func (a *App) pollTracker(ctx context.Context, launch bool, prefocused *bool) *Tracker {
	err := a.browser.attach(ctx, launch)
	if err == nil && !*prefocused {
		current, readErr := a.browser.TrackerExisting(ctx)
		if readErr != nil && (ctx.Err() != nil || isTerminalTrackerErr(readErr)) {
			err = readErr
		} else if readErr == nil && current.PageKind == "orders" {
			opened, focusErr := a.browser.FocusActiveOrderExisting(ctx)
			if focusErr != nil && (ctx.Err() != nil || isTerminalTrackerErr(focusErr)) {
				err = focusErr
			} else if opened {
				*prefocused = true
			}
		}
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
	defer a.monitorMu.Unlock()
	if a.monitorCancel != nil {
		a.monitorCancel()
		a.monitorCancel = nil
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
