// Package alert notices problems with the inverter and reports each one once when it starts and once when it ends.
package alert

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"fronius-dashboard/internal/collector"
	"fronius-dashboard/internal/store"
)

const (
	checkInterval = time.Minute
	heatWindow    = 2 * time.Hour
)

// Notifier delivers a message to the user.
type Notifier interface {
	Notify(ctx context.Context, title, message string) error
}

// Watcher checks for problems. Use one Watcher per database.
type Watcher struct {
	Store  *store.Store
	Latest func() collector.Snapshot
	// Notifier may be nil. Problems are then only listed in the dashboard.
	Notifier Notifier
	Place    Location
	// StartDate is midnight of the first collected day, in the inverter's time zone.
	StartDate time.Time
	Log       *slog.Logger

	// since remembers when each rule's present verdict began.
	since map[string]period
}

type period struct {
	verdict verdict
	start   time.Time
}

// Run checks every minute until ctx is cancelled.
func (w *Watcher) Run(ctx context.Context) {
	ticker := time.NewTicker(checkInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ticker.C:
		case <-ctx.Done():
			return
		}
		if err := w.check(ctx, time.Now()); err != nil && ctx.Err() == nil {
			w.Log.Error("alerts not checked", "error", err)
		}
		if err := w.deliver(ctx); err != nil && ctx.Err() == nil {
			w.Log.Warn("notification not delivered, will retry", "error", err)
		}
	}
}

func (w *Watcher) check(ctx context.Context, now time.Time) error {
	open, err := w.openAlerts(ctx)
	if err != nil {
		return err
	}
	findings, err := w.findings(ctx, now, open)
	if err != nil {
		return err
	}
	var problems []error
	for _, r := range rules {
		found := findings[r.name]
		lasted := w.track(r.name, found.verdict, now)
		alert, isOpen := open[r.name]
		switch {
		case found.verdict == bad && !isOpen && lasted >= r.badFor:
			w.Log.Warn("alert opened", "rule", r.name)
			problems = append(problems, w.Store.OpenAlert(ctx, r.name, found.message, now))
		case found.verdict == good && isOpen && lasted >= r.goodFor:
			w.Log.Info("alert closed", "rule", r.name)
			problems = append(problems, w.Store.CloseAlert(ctx, alert.ID, now))
		}
	}
	return errors.Join(problems...)
}

func (w *Watcher) openAlerts(ctx context.Context) (map[string]store.Alert, error) {
	alerts, err := w.Store.OpenAlerts(ctx)
	if err != nil {
		return nil, err
	}
	open := make(map[string]store.Alert, len(alerts))
	for _, a := range alerts {
		open[a.Rule] = a
	}
	return open, nil
}

func (w *Watcher) findings(ctx context.Context, now time.Time, open map[string]store.Alert) (map[string]finding, error) {
	readings, err := w.Store.Readings(ctx, now.Add(-heatWindow), now)
	if err != nil {
		return nil, err
	}
	balance, err := w.balance(ctx, now, open)
	if err != nil {
		return nil, err
	}
	snapshot, elevation := w.Latest(), sunElevation(now, w.Place)
	return map[string]finding{
		faultRule.name:      checkFault(snapshot),
		contactRule.name:    checkContact(snapshot, elevation),
		productionRule.name: checkProduction(snapshot, elevation),
		heatRule.name:       checkHeat(readings),
		balanceRule.name:    balance,
	}, nil
}

// balance compares the last finished days with the days before them. While an alert is open, it keeps
// comparing with the days before the alert. Otherwise the problem would slowly become the usual state.
func (w *Watcher) balance(ctx context.Context, now time.Time, open map[string]store.Alert) (finding, error) {
	yesterday := w.midnight(now).AddDate(0, 0, -1)
	reference := yesterday
	if alert, isOpen := open[balanceRule.name]; isOpen {
		reference = w.midnight(alert.OpenedAt).AddDate(0, 0, -1)
	}
	recent, err := w.totals(ctx, yesterday.AddDate(0, 0, 1-recentDays), yesterday)
	if err != nil {
		return finding{}, err
	}
	usual, err := w.totals(ctx, reference.AddDate(0, 0, 1-balanceWindowDays), reference.AddDate(0, 0, -recentDays))
	if err != nil {
		return finding{}, err
	}
	return checkBalance(usual, recent), nil
}

func (w *Watcher) totals(ctx context.Context, first, last time.Time) ([]store.DayTotal, error) {
	if first.Before(w.StartDate) {
		first = w.StartDate
	}
	return w.Store.DayTotals(ctx, first, last)
}

func (w *Watcher) midnight(at time.Time) time.Time {
	local := at.In(w.StartDate.Location())
	return time.Date(local.Year(), local.Month(), local.Day(), 0, 0, 0, 0, local.Location())
}

// track returns how long the rule has had this verdict without interruption.
func (w *Watcher) track(name string, v verdict, now time.Time) time.Duration {
	if current, ok := w.since[name]; ok && current.verdict == v {
		return now.Sub(current.start)
	}
	if w.since == nil {
		w.since = map[string]period{}
	}
	w.since[name] = period{v, now}
	return 0
}

// deliver sends what was not sent yet, in order. After a failure, the rest waits for the next check.
func (w *Watcher) deliver(ctx context.Context) error {
	alerts, err := w.Store.UnsentAlerts(ctx)
	if err != nil {
		return err
	}
	for _, a := range alerts {
		if !a.OpenSent {
			if err := w.notify(ctx, Title(a.Rule), a.Message); err != nil {
				return err
			}
			if err := w.Store.MarkAlertSent(ctx, a.ID, false); err != nil {
				return err
			}
		}
		if a.ClosedAt == nil {
			continue
		}
		lasted := a.ClosedAt.Sub(a.OpenedAt).Round(time.Minute)
		if err := w.notify(ctx, "Solved: "+Title(a.Rule), "The problem is over. It lasted "+describe(lasted)+"."); err != nil {
			return err
		}
		if err := w.Store.MarkAlertSent(ctx, a.ID, true); err != nil {
			return err
		}
	}
	return nil
}

func (w *Watcher) notify(ctx context.Context, title, message string) error {
	if w.Notifier == nil {
		return nil
	}
	return w.Notifier.Notify(ctx, title, message)
}

// Title returns a readable name for a rule.
func Title(name string) string {
	for _, r := range rules {
		if r.name == name {
			return r.title
		}
	}
	return name
}

func describe(duration time.Duration) string {
	const day = 24 * time.Hour
	switch {
	case duration >= 2*day:
		return fmt.Sprintf("%d days", int(duration/day))
	case duration >= 2*time.Hour:
		return fmt.Sprintf("%d hours", int(duration.Hours()))
	default:
		return fmt.Sprintf("%d minutes", int(duration.Minutes()))
	}
}
