package store

import (
	"context"
	"database/sql"
	"fmt"
	"time"
)

// Alert is a problem the program noticed.
type Alert struct {
	ID       int64
	Rule     string
	Message  string
	OpenedAt time.Time
	// ClosedAt is nil while the problem lasts.
	ClosedAt *time.Time
	// OpenSent and CloseSent tell which notifications were delivered.
	OpenSent, CloseSent bool
}

const selectAlerts = "SELECT id, rule, message, opened_at, closed_at, open_sent, close_sent FROM alerts "

// OpenAlert stores a new problem. There can be only one open alert per rule.
func (s *Store) OpenAlert(ctx context.Context, rule, message string, at time.Time) error {
	if _, err := s.db.ExecContext(ctx, "INSERT INTO alerts (rule, message, opened_at) VALUES (?, ?, ?)",
		rule, message, at.Unix()); err != nil {
		return fmt.Errorf("open alert %s: %w", rule, err)
	}
	return nil
}

// CloseAlert marks a problem as solved.
func (s *Store) CloseAlert(ctx context.Context, id int64, at time.Time) error {
	if _, err := s.db.ExecContext(ctx, "UPDATE alerts SET closed_at = ? WHERE id = ? AND closed_at IS NULL", at.Unix(), id); err != nil {
		return fmt.Errorf("close alert %d: %w", id, err)
	}
	return nil
}

// MarkAlertSent notes delivered notifications: that the problem started, or also that it ended.
func (s *Store) MarkAlertSent(ctx context.Context, id int64, closing bool) error {
	if _, err := s.db.ExecContext(ctx, "UPDATE alerts SET open_sent = 1, close_sent = ? WHERE id = ?", closing, id); err != nil {
		return fmt.Errorf("mark alert %d as sent: %w", id, err)
	}
	return nil
}

// OpenAlerts returns the problems that still last.
func (s *Store) OpenAlerts(ctx context.Context) ([]Alert, error) {
	return s.alerts(ctx, selectAlerts+"WHERE closed_at IS NULL ORDER BY id")
}

// UnsentAlerts returns the alerts with notifications that were not delivered yet, oldest first.
func (s *Store) UnsentAlerts(ctx context.Context) ([]Alert, error) {
	return s.alerts(ctx, selectAlerts+"WHERE open_sent = 0 OR (closed_at IS NOT NULL AND close_sent = 0) ORDER BY id")
}

// Alerts returns the alerts opened from start up to end, newest first.
func (s *Store) Alerts(ctx context.Context, start, end time.Time) ([]Alert, error) {
	return s.alerts(ctx, selectAlerts+"WHERE opened_at >= ? AND opened_at < ? ORDER BY id DESC", start.Unix(), end.Unix())
}

func (s *Store) alerts(ctx context.Context, query string, arguments ...any) ([]Alert, error) {
	rows, err := s.db.QueryContext(ctx, query, arguments...)
	if err != nil {
		return nil, fmt.Errorf("read alerts: %w", err)
	}
	defer func() { _ = rows.Close() }()
	var alerts []Alert
	for rows.Next() {
		var a Alert
		var openedAt int64
		var closedAt sql.NullInt64
		if err := rows.Scan(&a.ID, &a.Rule, &a.Message, &openedAt, &closedAt, &a.OpenSent, &a.CloseSent); err != nil {
			return nil, fmt.Errorf("read alerts: %w", err)
		}
		a.OpenedAt = time.Unix(openedAt, 0).UTC()
		if closedAt.Valid {
			a.ClosedAt = new(time.Unix(closedAt.Int64, 0).UTC())
		}
		alerts = append(alerts, a)
	}
	return alerts, rows.Err()
}
