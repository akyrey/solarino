// Package alert notices problems with the inverter and reports each one once when it starts and once when it ends.
package alert

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"time"

	"github.com/akyrey/solarino/internal/collector"
	"github.com/akyrey/solarino/internal/store"
)

const (
	checkInterval = time.Minute
	heatWindow    = 2 * time.Hour
	// A verdict survives this long without confirmation, so one failed request does not restart the waiting time.
	maxUnconfirmed = 5 * time.Minute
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
	// start and confirmed are when the verdict was first and last reached.
	start, confirmed time.Time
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
	history, err := w.Store.Alerts(ctx, time.Unix(0, 0), now.Add(time.Second))
	if err != nil {
		return err
	}
	latest := map[string]store.Alert{}
	for _, a := range slices.Backward(history) { // History is newest first, so the newest remains.
		latest[a.Rule] = a
	}
	findings, err := w.findings(ctx, now, latest[heatRule.name], history)
	if err != nil {
		return err
	}
	var problems []error
	for _, r := range rules {
		found := findings[r.name]
		lasted := w.track(r.name, found.verdict, now)
		alert, exists := latest[r.name]
		isOpen := exists && alert.ClosedAt == nil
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

func (w *Watcher) findings(ctx context.Context, now time.Time, heat store.Alert, history []store.Alert) (map[string]finding, error) {
	readings, err := w.Store.Readings(ctx, now.Add(-heatWindow), now)
	if err != nil {
		return nil, err
	}
	balance, err := w.balance(ctx, now, history)
	if err != nil {
		return nil, err
	}
	var heatSolvedAt time.Time
	if heat.ClosedAt != nil {
		heatSolvedAt = *heat.ClosedAt
	}
	isHeatOpen := heat.ID != 0 && heat.ClosedAt == nil
	snapshot, elevation := w.Latest(), sunElevation(now, w.Place)
	return map[string]finding{
		faultRule.name:      checkFault(snapshot),
		contactRule.name:    checkContact(snapshot, elevation),
		productionRule.name: checkProduction(snapshot, elevation),
		heatRule.name:       checkHeat(readings, isHeatOpen, heatSolvedAt),
		balanceRule.name:    balance,
	}, nil
}

// balance compares the last finished days with the usual ones before them. Days with a balance alert are
// not usual. Otherwise a lasting problem would become normal, and its repair would look like a new problem.
func (w *Watcher) balance(ctx context.Context, now time.Time, history []store.Alert) (finding, error) {
	today := w.midnight(now)
	recent, err := w.totals(ctx, today.AddDate(0, 0, -recentDays), today.AddDate(0, 0, -1))
	if err != nil {
		return finding{}, err
	}
	var usual []store.DayTotal
	for day := today.AddDate(0, 0, -recentDays-1); len(usual) < usualDays && !day.Before(w.StartDate); day = day.AddDate(0, 0, -1) {
		if w.wasUnbalanced(day, history) {
			continue
		}
		total, err := w.totals(ctx, day, day)
		if err != nil {
			return finding{}, err
		}
		usual = append(usual, total...)
	}
	return checkBalance(usual, recent), nil
}

// wasUnbalanced tells whether a balance alert covers the day, including the days that led to it.
func (w *Watcher) wasUnbalanced(day time.Time, history []store.Alert) bool {
	return slices.ContainsFunc(history, func(a store.Alert) bool {
		return a.Rule == balanceRule.name && !day.Before(w.midnight(a.OpenedAt).AddDate(0, 0, -recentDays)) &&
			(a.ClosedAt == nil || day.Before(*a.ClosedAt))
	})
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

// track returns how long the rule has had this verdict. Short unknown moments in between do not count.
func (w *Watcher) track(name string, v verdict, now time.Time) time.Duration {
	if v == unknown {
		return 0
	}
	if w.since == nil {
		w.since = map[string]period{}
	}
	current, ok := w.since[name]
	if !ok || current.verdict != v || now.Sub(current.confirmed) > maxUnconfirmed {
		current = period{verdict: v, start: now}
	}
	current.confirmed = now
	w.since[name] = current
	return now.Sub(current.start)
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
