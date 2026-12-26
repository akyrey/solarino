package store

import (
	"context"
	"fmt"
	"time"
)

// Tariff is what a produced kWh earns, from the day ValidFrom until the next tariff.
type Tariff struct {
	ValidFrom time.Time
	// MicroEuros is the price per kWh in millionths of a euro, to avoid rounding errors.
	MicroEuros int64
}

// Tariffs returns all tariffs, oldest first. Their days start at midnight in zone.
func (s *Store) Tariffs(ctx context.Context, zone *time.Location) ([]Tariff, error) {
	rows, err := s.db.QueryContext(ctx, "SELECT valid_from, micro_euros FROM tariffs ORDER BY valid_from")
	if err != nil {
		return nil, fmt.Errorf("read tariffs: %w", err)
	}
	defer func() { _ = rows.Close() }()
	var tariffs []Tariff
	for rows.Next() {
		var date string
		var t Tariff
		if err := rows.Scan(&date, &t.MicroEuros); err != nil {
			return nil, fmt.Errorf("read tariffs: %w", err)
		}
		if t.ValidFrom, err = time.ParseInLocation(time.DateOnly, date, zone); err != nil {
			return nil, fmt.Errorf("read tariffs: %w", err)
		}
		tariffs = append(tariffs, t)
	}
	return tariffs, rows.Err()
}

// SaveTariff adds a tariff, or replaces the one that starts on the same day.
func (s *Store) SaveTariff(ctx context.Context, tariff Tariff) error {
	if _, err := s.db.ExecContext(ctx, `INSERT INTO tariffs (valid_from, micro_euros) VALUES (?, ?)
ON CONFLICT (valid_from) DO UPDATE SET micro_euros = excluded.micro_euros`, dateOf(tariff.ValidFrom), tariff.MicroEuros); err != nil {
		return fmt.Errorf("save tariff: %w", err)
	}
	return nil
}

// DeleteTariff removes the tariff that starts on day. It reports whether there was one.
func (s *Store) DeleteTariff(ctx context.Context, day time.Time) (bool, error) {
	result, err := s.db.ExecContext(ctx, "DELETE FROM tariffs WHERE valid_from = ?", dateOf(day))
	if err != nil {
		return false, fmt.Errorf("delete tariff: %w", err)
	}
	deleted, err := result.RowsAffected()
	return deleted > 0, err
}
