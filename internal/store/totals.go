package store

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/akyrey/solarino/internal/fronius"
)

// DayTotal summarises the readings of one local day. Optional values are nil when nothing was recorded.
type DayTotal struct {
	Day      time.Time
	EnergyWh float64
	Readings int
	// RecordedSeconds is how much of the day the readings cover.
	RecordedSeconds float64
	// PeakPowerW is the highest average power of a single reading, normally five minutes.
	PeakPowerW *float64
	// MomentaryPeakW is the highest power the inverter itself noted.
	MomentaryPeakW  *float64
	MaxTemperatureC *float64
	DC1EnergyWh     *float64
	DC2EnergyWh     *float64
}

// A day counts as fully recorded from this share on. Single missing readings do not matter.
const fullCoverage = 0.98

// IsRecorded tells whether the readings cover the whole day. The current day always counts as recorded.
func (t DayTotal) IsRecorded(today time.Time) bool {
	length := NextMidnight(t.Day).Sub(t.Day).Seconds()
	return t.Day.Equal(today) || t.RecordedSeconds >= length*fullCoverage
}

const selectTotals = `
SELECT r.key, coalesce(sum(readings.energy_wh), 0), count(readings.time),
       coalesce(sum(readings.interval_seconds), 0), max(readings.power_w),
       (SELECT max_power_w FROM daily_peaks WHERE day = r.value ->> 0), max(readings.temperature_c),
       sum(readings.dc1_voltage_v * readings.dc1_current_a * readings.interval_seconds) / 3600,
       sum(readings.dc2_voltage_v * readings.dc2_current_a * readings.interval_seconds) / 3600
FROM json_each(?) AS r
LEFT JOIN readings ON readings.time >= r.value ->> 1 AND readings.time < r.value ->> 2
GROUP BY r.key ORDER BY r.key`

// DayTotals summarises each day from first to last, both included. Both must be local midnights.
func (s *Store) DayTotals(ctx context.Context, first, last time.Time) ([]DayTotal, error) {
	var days []time.Time
	var ranges [][3]any
	for day := first; !day.After(last); day = NextMidnight(day) {
		days = append(days, day)
		ranges = append(ranges, [3]any{dateOf(day), day.Unix(), NextMidnight(day).Unix()})
	}
	if len(days) == 0 {
		return nil, nil
	}
	parameter, err := json.Marshal(ranges)
	if err != nil {
		return nil, err
	}
	rows, err := s.db.QueryContext(ctx, selectTotals, string(parameter))
	if err != nil {
		return nil, fmt.Errorf("read daily totals: %w", err)
	}
	defer func() { _ = rows.Close() }()
	totals := make([]DayTotal, 0, len(days))
	for rows.Next() {
		var index int
		var t DayTotal
		if err := rows.Scan(&index, &t.EnergyWh, &t.Readings, &t.RecordedSeconds, &t.PeakPowerW,
			&t.MomentaryPeakW, &t.MaxTemperatureC, &t.DC1EnergyWh, &t.DC2EnergyWh); err != nil {
			return nil, fmt.Errorf("read daily totals: %w", err)
		}
		t.Day = days[index]
		totals = append(totals, t)
	}
	return totals, rows.Err()
}

// NextMidnight returns the start of the day after day, in day's location.
func NextMidnight(day time.Time) time.Time {
	return time.Date(day.Year(), day.Month(), day.Day()+1, 0, 0, 0, 0, day.Location())
}

// Events returns inverter errors and events from start up to end, newest first.
func (s *Store) Events(ctx context.Context, start, end time.Time) ([]fronius.Event, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT time, kind, code, description, details FROM inverter_events
WHERE time >= ? AND time < ? ORDER BY time DESC, kind, code`, start.Unix(), end.Unix())
	if err != nil {
		return nil, fmt.Errorf("read events: %w", err)
	}
	defer func() { _ = rows.Close() }()
	var events []fronius.Event
	for rows.Next() {
		var seconds int64
		var details *string
		var e fronius.Event
		if err := rows.Scan(&seconds, &e.Kind, &e.Code, &e.Description, &details); err != nil {
			return nil, fmt.Errorf("read events: %w", err)
		}
		e.Time = time.Unix(seconds, 0).UTC()
		if details != nil {
			e.Details = json.RawMessage(*details)
		}
		events = append(events, e)
	}
	return events, rows.Err()
}

// ContactChange marks when the inverter started or stopped answering.
type ContactChange struct {
	Time  time.Time
	State State
}

// ContactChanges returns changes of contact from start up to end, newest first. Changes between
// status codes while the inverter keeps answering are left out: at dusk they happen twice a minute.
func (s *Store) ContactChanges(ctx context.Context, start, end time.Time) ([]ContactChange, error) {
	rows, err := s.db.QueryContext(ctx, `
SELECT time, state FROM (
    SELECT id, time, state, lag(state) OVER (ORDER BY id) AS previous FROM status_changes WHERE time < ?2)
WHERE time >= ?1 AND previous IS NOT NULL AND state <> previous ORDER BY id DESC`, start.Unix(), end.Unix())
	if err != nil {
		return nil, fmt.Errorf("read contact changes: %w", err)
	}
	defer func() { _ = rows.Close() }()
	var changes []ContactChange
	for rows.Next() {
		var seconds int64
		var c ContactChange
		if err := rows.Scan(&seconds, &c.State); err != nil {
			return nil, fmt.Errorf("read contact changes: %w", err)
		}
		c.Time = time.Unix(seconds, 0).UTC()
		changes = append(changes, c)
	}
	return changes, rows.Err()
}

// Ping checks that the database answers.
func (s *Store) Ping(ctx context.Context) error {
	_, err := s.db.ExecContext(ctx, "SELECT 1")
	return err
}
