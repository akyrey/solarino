package collector

import (
	"context"
	"time"

	"fronius-dashboard/internal/fronius"
	"fronius-dashboard/internal/store"
)

const (
	// refreshInterval is the pause before the same day is downloaded again.
	refreshInterval = 30 * time.Minute
	// settleTime allows the inverter to write the day's last readings after midnight.
	settleTime = 15 * time.Minute
	// emptyDayPatience is how long a day without any readings is tried again.
	emptyDayPatience = 7 * 24 * time.Hour
)

func (c *Collector) downloadArchive(ctx context.Context) {
	// An earlier run may have sent an archive request just before this one started.
	wait(ctx, fronius.ArchivePause)
	for ctx.Err() == nil {
		states, err := c.store.Days(ctx)
		if err != nil {
			c.log.Error("collected days not read", "error", err)
			wait(ctx, idleInterval)
			continue
		}
		day, found := nextDay(c.config.StartDate, c.now(), states)
		if !found {
			wait(ctx, idleInterval)
			continue
		}
		c.downloadDay(ctx, day, states[day.Format(time.DateOnly)])
	}
}

// nextDay chooses the day to download: today if due, otherwise the unfinished day that has waited
// longest. Days never tried come first, so days that keep failing cannot block the others.
func nextDay(start, now time.Time, states map[string]store.DayState) (time.Time, bool) {
	isDue := func(state store.DayState) bool {
		return !state.Complete && now.Sub(state.AttemptedAt) >= refreshInterval
	}

	today := startOfDay(now)
	if !today.Before(start) && isDue(states[today.Format(time.DateOnly)]) {
		return today, true
	}
	var next, lastAttempt time.Time
	found := false
	for day := start; day.Before(today); day = nextMidnight(day) {
		state := states[day.Format(time.DateOnly)]
		if isDue(state) && (!found || state.AttemptedAt.Before(lastAttempt)) {
			next, lastAttempt, found = day, state.AttemptedAt, true
		}
	}
	return next, found
}

func (c *Collector) downloadDay(ctx context.Context, day time.Time, previous store.DayState) {
	log := c.log.With("day", day.Format(time.DateOnly))
	archive, err := c.inverter.ArchiveDay(ctx, day)
	if ctx.Err() != nil {
		return
	}
	if err != nil {
		log.Warn("archive not downloaded", "error", err)
		c.markAttempt(ctx, day)
		return
	}

	inside := withinDay(archive, day)
	if dropped := len(archive.Readings) - len(inside.Readings); dropped > 0 {
		log.Warn("dropped readings outside the day", "count", dropped)
	}
	now := c.now()
	state := store.DayState{AttemptedAt: now, Complete: isComplete(day, now, previous.FirstAttemptedAt, len(inside.Readings))}
	if err := c.store.SaveArchive(ctx, day, inside, state); err != nil {
		log.Error("archive not stored", "error", err)
		c.markAttempt(ctx, day)
		return
	}
	log.Info("archive stored", "readings", len(inside.Readings), "events", len(inside.Events), "complete", state.Complete)
}

func (c *Collector) markAttempt(ctx context.Context, day time.Time) {
	if err := c.store.MarkAttempt(ctx, day, time.Now()); err != nil {
		c.log.Error("attempt not stored", "error", err)
	}
}

// withinDay drops readings that belong to another day. The inverter is known to miscalculate times
// on days when the clock changes, and such readings would overwrite those of the neighbouring day.
func withinDay(archive fronius.ArchiveDay, day time.Time) fronius.ArchiveDay {
	end := nextMidnight(day)
	readings := make([]fronius.Reading, 0, len(archive.Readings))
	for _, reading := range archive.Readings {
		if !reading.Time.Before(day) && reading.Time.Before(end) {
			readings = append(readings, reading)
		}
	}
	return fronius.ArchiveDay{Readings: readings, Events: archive.Events}
}

// isComplete tells whether data downloaded at now is final. A day without readings is final only
// after a week of trying. firstAttempt is zero if the day was never tried before.
func isComplete(day, now, firstAttempt time.Time, readings int) bool {
	if now.Before(nextMidnight(day).Add(settleTime)) {
		return false
	}
	triedLongEnough := !firstAttempt.IsZero() && now.Sub(firstAttempt) >= emptyDayPatience
	return readings > 0 || triedLongEnough
}

func startOfDay(t time.Time) time.Time {
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, t.Location())
}

func nextMidnight(day time.Time) time.Time {
	return time.Date(day.Year(), day.Month(), day.Day()+1, 0, 0, 0, 0, day.Location())
}

func wait(ctx context.Context, duration time.Duration) {
	select {
	case <-time.After(duration):
	case <-ctx.Done():
	}
}
