package store

import (
	"context"
	"fmt"
	"time"

	"github.com/akyrey/solarino/internal/fronius"
)

// State tells how the inverter answers live requests.
type State string

const (
	StateOnline State = "online"
	// StateDeviceError means the Datamanager answered, but could not read the inverter.
	StateDeviceError State = "device_error"
	StateUnreachable State = "unreachable"
)

// Status is the outcome of one live request. Codes are nil when they were not reported.
type Status struct {
	Time       time.Time
	State      State
	StatusCode *int
	ErrorCode  *int
	APICode    *int
}

// RecordStatus stores the status if it differs from the last one stored.
func (s *Store) RecordStatus(ctx context.Context, status Status) error {
	_, err := s.db.ExecContext(ctx, `
INSERT INTO status_changes (time, state, status_code, error_code, api_code)
SELECT ?1, ?2, ?3, ?4, ?5
WHERE NOT EXISTS (
    SELECT 1 FROM (SELECT * FROM status_changes ORDER BY id DESC LIMIT 1)
    WHERE state = ?2 AND status_code IS ?3 AND error_code IS ?4 AND api_code IS ?5)`,
		status.Time.Unix(), string(status.State), status.StatusCode, status.ErrorCode, status.APICode)
	if err != nil {
		return fmt.Errorf("record status: %w", err)
	}
	return nil
}

// SavePeaks stores the day's peaks, replacing earlier ones. The latest values win, even if lower,
// because the inverter may still report yesterday's peaks when it wakes up.
func (s *Store) SavePeaks(ctx context.Context, day time.Time, peaks fronius.Peaks) error {
	_, err := s.db.ExecContext(ctx, `
INSERT INTO daily_peaks (day, max_power_w, max_ac_voltage_v, max_dc_voltage_v) VALUES (?, ?, ?, ?)
ON CONFLICT (day) DO UPDATE SET max_power_w = excluded.max_power_w,
    max_ac_voltage_v = excluded.max_ac_voltage_v, max_dc_voltage_v = excluded.max_dc_voltage_v`,
		dateOf(day), peaks.DayMaxPowerW, peaks.DayMaxACVoltageV, peaks.DayMaxDCVoltageV)
	if err != nil {
		return fmt.Errorf("save peaks of %s: %w", dateOf(day), err)
	}
	return nil
}
