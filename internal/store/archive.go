package store

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"github.com/akyrey/solarino/internal/fronius"
)

// DayState tells how far the download of one day has come.
type DayState struct {
	// FirstAttemptedAt is set by the store when it saves a day for the first time.
	FirstAttemptedAt time.Time
	AttemptedAt      time.Time
	// Complete means the day is over and never needs to be downloaded again.
	Complete bool
}

const upsertReading = `
INSERT INTO readings (time, interval_seconds, energy_wh, power_w, dc1_voltage_v, dc1_current_a,
                      dc2_voltage_v, dc2_current_a, ac_voltage_v, ac_current_a, temperature_c)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
ON CONFLICT (time) DO UPDATE SET
    interval_seconds = excluded.interval_seconds, energy_wh = excluded.energy_wh, power_w = excluded.power_w,
    dc1_voltage_v = excluded.dc1_voltage_v, dc1_current_a = excluded.dc1_current_a,
    dc2_voltage_v = excluded.dc2_voltage_v, dc2_current_a = excluded.dc2_current_a,
    ac_voltage_v = excluded.ac_voltage_v, ac_current_a = excluded.ac_current_a,
    temperature_c = excluded.temperature_c`

const upsertEvent = `
INSERT INTO inverter_events (time, kind, code, description, details) VALUES (?, ?, ?, ?, ?)
ON CONFLICT (time, kind, code) DO UPDATE SET description = excluded.description, details = excluded.details`

const upsertDay = `
INSERT INTO collection_days (day, first_attempted_at, attempted_at, complete) VALUES (?1, ?2, ?2, ?3)
ON CONFLICT (day) DO UPDATE SET attempted_at = excluded.attempted_at, complete = max(complete, excluded.complete)`

// SaveArchive stores a downloaded day and its state, all or nothing. Data stored earlier is updated.
func (s *Store) SaveArchive(ctx context.Context, day time.Time, archive fronius.ArchiveDay, state DayState) error {
	err := inTransaction(ctx, s.db, func(tx *sql.Tx) error {
		if err := saveReadings(ctx, tx, archive.Readings); err != nil {
			return err
		}
		for _, e := range archive.Events {
			if _, err := tx.ExecContext(ctx, upsertEvent,
				e.Time.Unix(), string(e.Kind), e.Code, e.Description, optionalText(e.Details)); err != nil {
				return err
			}
		}
		_, err := tx.ExecContext(ctx, upsertDay, dateOf(day), state.AttemptedAt.Unix(), state.Complete)
		return err
	})
	if err != nil {
		return fmt.Errorf("save %s: %w", dateOf(day), err)
	}
	return nil
}

func saveReadings(ctx context.Context, tx *sql.Tx, readings []fronius.Reading) error {
	statement, err := tx.PrepareContext(ctx, upsertReading)
	if err != nil {
		return err
	}
	defer func() { _ = statement.Close() }()
	for _, r := range readings {
		if _, err := statement.ExecContext(ctx, r.Time.Unix(), r.IntervalSeconds, r.EnergyWh, r.PowerW,
			r.DC1VoltageV, r.DC1CurrentA, r.DC2VoltageV, r.DC2CurrentA,
			r.ACVoltageV, r.ACCurrentA, r.TemperatureC); err != nil {
			return err
		}
	}
	return nil
}

// MarkAttempt notes a failed download, so other days get their turn before the next try.
func (s *Store) MarkAttempt(ctx context.Context, day, at time.Time) error {
	if _, err := s.db.ExecContext(ctx, upsertDay, dateOf(day), at.Unix(), false); err != nil {
		return fmt.Errorf("mark attempt for %s: %w", dateOf(day), err)
	}
	return nil
}

// Days returns the state of every day that was attempted, by date (YYYY-MM-DD).
func (s *Store) Days(ctx context.Context) (map[string]DayState, error) {
	rows, err := s.db.QueryContext(ctx, "SELECT day, first_attempted_at, attempted_at, complete FROM collection_days")
	if err != nil {
		return nil, fmt.Errorf("read collected days: %w", err)
	}
	defer func() { _ = rows.Close() }()
	days := map[string]DayState{}
	for rows.Next() {
		var date string
		var firstAttemptedAt, attemptedAt int64
		var complete bool
		if err := rows.Scan(&date, &firstAttemptedAt, &attemptedAt, &complete); err != nil {
			return nil, fmt.Errorf("read collected days: %w", err)
		}
		days[date] = DayState{
			FirstAttemptedAt: time.Unix(firstAttemptedAt, 0).UTC(),
			AttemptedAt:      time.Unix(attemptedAt, 0).UTC(),
			Complete:         complete,
		}
	}
	return days, rows.Err()
}

// NewestReading returns the time of the newest stored reading, or nil if there is none.
func (s *Store) NewestReading(ctx context.Context) (*time.Time, error) {
	var seconds sql.NullInt64
	if err := s.db.QueryRowContext(ctx, "SELECT max(time) FROM readings").Scan(&seconds); err != nil {
		return nil, fmt.Errorf("read newest reading: %w", err)
	}
	if !seconds.Valid {
		return nil, nil
	}
	return new(time.Unix(seconds.Int64, 0).UTC()), nil
}

// Readings returns the readings from start up to, but not including, end, in time order.
func (s *Store) Readings(ctx context.Context, start, end time.Time) ([]fronius.Reading, error) {
	rows, err := s.db.QueryContext(ctx, `
SELECT time, interval_seconds, energy_wh, power_w, dc1_voltage_v, dc1_current_a,
       dc2_voltage_v, dc2_current_a, ac_voltage_v, ac_current_a, temperature_c
FROM readings WHERE time >= ? AND time < ? ORDER BY time`, start.Unix(), end.Unix())
	if err != nil {
		return nil, fmt.Errorf("read readings: %w", err)
	}
	defer func() { _ = rows.Close() }()
	var readings []fronius.Reading
	for rows.Next() {
		var seconds int64
		var r fronius.Reading
		if err := rows.Scan(&seconds, &r.IntervalSeconds, &r.EnergyWh, &r.PowerW,
			&r.DC1VoltageV, &r.DC1CurrentA, &r.DC2VoltageV, &r.DC2CurrentA,
			&r.ACVoltageV, &r.ACCurrentA, &r.TemperatureC); err != nil {
			return nil, fmt.Errorf("read readings: %w", err)
		}
		r.Time = time.Unix(seconds, 0).UTC()
		readings = append(readings, r)
	}
	return readings, rows.Err()
}

func dateOf(day time.Time) string { return day.Format(time.DateOnly) }

func optionalText(value []byte) *string {
	if len(value) == 0 {
		return nil
	}
	text := string(value)
	return &text
}
