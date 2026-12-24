package main

import (
	"context"
	"errors"
	"time"
)

// What a wait can end with. An order that is over ends it with its status key:
// delivered, cancelled or refunded.
const (
	eventNear    = "within_distance"
	eventNoOrder = "no_order"
	eventTimeout = "timeout"
)

const (
	noOrderPatience   = 60 * time.Second // how long the order page may be out of sight
	blindPatience     = 60 * time.Second // the same, before the desktop app says so
	maxFailedReadings = 5
)

// orderWatch follows one order over many readings and reports each event once.
type orderWatch struct {
	ref    string
	active bool // the order has been seen in progress
	near   bool // the distance was already reported
}

// advance takes one reading and mutates the watch state. within is the distance
// in metres to report, 0 for none.
func (w *orderWatch) advance(tracker *Tracker, within int) string {
	order := tracker.Order
	if order == nil || tracker.Stale {
		return ""
	}
	other := w.ref != "" && order.OrderRef != "" && order.OrderRef != w.ref
	if order.finished() {
		// Looking at some older order must not end the one being followed.
		if !w.active || other {
			return ""
		}
		*w = orderWatch{}
		return order.StatusKey
	}
	if !w.active || other {
		*w = orderWatch{active: true}
	}
	if order.OrderRef != "" {
		w.ref = order.OrderRef
	}
	// Before pickup the rider may pass by on the way to the restaurant.
	if within > 0 && !w.near && order.Stage >= 3 && order.DistanceM > 0 && order.DistanceM <= within {
		w.near = true
		return eventNear
	}
	return ""
}

// step takes one reading and returns the event it brings, or "". It commits
// the state immediately for callers that do not have an external side effect.
func (w *orderWatch) step(tracker *Tracker, within int) string {
	return w.advance(tracker, within)
}

// preview computes an event without committing it. The caller can commit the
// returned state after a notification or another external side effect succeeds.
func (w *orderWatch) preview(tracker *Tracker, within int) (string, orderWatch) {
	next := *w
	event := next.advance(tracker, within)
	return event, next
}

// sightWatch notices when an order in progress can no longer be followed.
// Without it, silence would look the same as "the rider is not here yet".
type sightWatch struct {
	unpaid bool      // the order was waiting for payment, so leaving its page is normal
	since  time.Time // since when nothing current could be read
	told   bool      // this gap was already reported
}

// step takes one reading and returns true once per gap, when it has lasted for
// blindPatience. following says whether an order is still in progress.
func (s *sightWatch) step(following bool, tracker *Tracker, now time.Time) bool {
	order := tracker.Order
	// While an order is followed, a finished one on screen is some other order.
	if !following || (order != nil && !tracker.Stale && !order.finished()) {
		*s = sightWatch{unpaid: following && order.StatusKey == "pending_payment"}
		return false
	}
	if s.unpaid || s.told {
		return false
	}
	if s.since.IsZero() {
		s.since = now
	}
	s.told = now.Sub(s.since) >= blindPatience
	return s.told
}

// blindText is the system notification for a gap.
func blindText(tracker *Tracker) (title, body string) {
	reason := "独立浏览器离开了订单页。"
	switch {
	case tracker.LoginRequired:
		reason = "饿了么要求重新登录或验证。"
	case tracker.Error != "":
		reason = "独立浏览器已关闭或没有响应，也可能有弹窗在等你处理。"
	case tracker.Stale:
		reason = "官方订单页一直刷新失败。"
	case tracker.Order != nil:
		reason = "独立浏览器现在显示的是另一笔已结束的订单。"
	case tracker.PageKind == "orders" || tracker.PageKind == "order_detail":
		reason = "订单页上读不到这笔订单的状态。"
	}
	return "暂时看不到骑手进度", reason + "恢复之前不会有靠近或送达提醒，请在看板点“打开订单”查看。"
}

// alertText is the system notification for an event.
func alertText(event string, order *OrderProgress) (title, body string) {
	switch event {
	case eventNear:
		return "骑手快到了", order.Distance + "，准备取餐吧。"
	case "delivered":
		return "外卖已送达", "官方页面显示：" + order.RawStatus + "。趁热吃！"
	default:
		return "订单" + order.StatusLabel, "这笔订单已经结束，详情请看官方订单页。"
	}
}

// WaitForOrder watches the order page until the rider is at or within the
// requested distance (0 to skip that), the order is over, or the limit has
// passed. progress is called after every reading.
func (b *BrowserManager) WaitForOrder(ctx context.Context, within int, limit, every time.Duration, progress func()) (string, *Tracker, error) {
	var (
		watch    orderWatch
		last     *Tracker
		failures int
		focus    orderFocus
		deadline = time.Now().Add(limit)
		lastSeen = time.Now()
	)
	for {
		tracker, err := b.watchOnce(ctx, &focus)
		var actionErr *ActionError
		switch {
		case ctx.Err() != nil:
			return "", nil, ctx.Err()
		case errors.As(err, &actionErr) && (actionErr.Code == "browser_closed" || actionErr.Code == "dialog_open"):
			return "", nil, err // needs the user
		case err != nil:
			if failures++; failures >= maxFailedReadings {
				return "", nil, err
			}
		default:
			failures = 0
			if tracker.LoginRequired {
				return "", nil, &ActionError{Code: "login_required", Message: "官方页面要求重新登录，请在独立浏览器窗口里手动登录后再继续追踪。"}
			}
			first := last == nil || last.Order == nil
			last = tracker
			if tracker.Order != nil {
				lastSeen = time.Now()
				// Nothing to wait for: the order was over before the wait began.
				if first && !watch.active && tracker.Order.finished() && !tracker.Stale {
					return tracker.Order.StatusKey, tracker, nil
				}
			}
			if event := watch.step(tracker, within); event != "" {
				return event, tracker, nil
			}
		}
		if progress != nil {
			progress()
		}
		if last != nil && time.Since(lastSeen) >= noOrderPatience {
			return eventNoOrder, last, nil
		}
		if time.Now().Add(every).After(deadline) {
			return eventTimeout, last, nil
		}
		select {
		case <-ctx.Done():
			return "", nil, ctx.Err()
		case <-time.After(every):
		}
	}
}

// watchOnce reads the order page, opening the active order if the browser shows
// the order list. It never reopens a window the user has closed.
func (b *BrowserManager) watchOnce(ctx context.Context, focus *orderFocus) (*Tracker, error) {
	if err := b.AttachExisting(ctx); err != nil {
		return nil, err
	}
	if err := b.keepOrderOpen(ctx, focus); err != nil {
		return nil, err
	}
	return b.LiveTrackerExisting(ctx)
}

// orderBrief is all an agent needs after a wait.
type orderBrief struct {
	Reason       string `json:"reason"`
	StatusKey    string `json:"status_key,omitempty"`
	Status       string `json:"status,omitempty"`
	ETA          string `json:"eta,omitempty"`
	Distance     string `json:"distance,omitempty"`
	DistanceM    int    `json:"distance_m,omitempty"`
	PageLoadedAt string `json:"page_loaded_at,omitempty"`
	Stale        bool   `json:"stale,omitempty"`
	Notice       string `json:"notice,omitempty"`
}

func briefOrder(reason string, tracker *Tracker) orderBrief {
	brief := orderBrief{Reason: reason}
	if tracker == nil {
		return brief
	}
	brief.PageLoadedAt, brief.Stale = tracker.PageLoadedAt, tracker.Stale
	if order := tracker.Order; order != nil {
		brief.StatusKey, brief.Status, brief.ETA = order.StatusKey, order.RawStatus, order.ETA
		brief.Distance, brief.DistanceM = order.Distance, order.DistanceM
	} else {
		brief.Notice = tracker.Notice
	}
	return brief
}
