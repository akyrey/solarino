// Package config reads the application's settings from environment variables.
package config

import (
	"cmp"
	"errors"
	"fmt"
	"time"
)

// TimeZone is the inverter's time zone. Days begin and end at midnight there.
const TimeZone = "Europe/Rome"

// Config holds the application's settings.
type Config struct {
	InverterURL  string
	StartDate    time.Time
	DatabasePath string
	BackupDir    string
	// ListenAddress is where the web server accepts connections.
	ListenAddress string
}

// Load reads the settings through getenv and reports all problems together.
func Load(getenv func(string) string) (Config, error) {
	zone, err := time.LoadLocation(TimeZone)
	if err != nil {
		return Config{}, fmt.Errorf("time zone: %w", err)
	}
	var problems []error
	inverterURL := getenv("INVERTER_URL")
	if inverterURL == "" {
		problems = append(problems, errors.New("INVERTER_URL is not set"))
	}
	startDate, err := time.ParseInLocation(time.DateOnly, getenv("START_DATE"), zone)
	if err != nil {
		problems = append(problems, errors.New("START_DATE must look like 2026-12-01"))
	}
	if len(problems) > 0 {
		return Config{}, errors.Join(problems...)
	}
	return Config{
		InverterURL:   inverterURL,
		StartDate:     startDate,
		DatabasePath:  cmp.Or(getenv("DATABASE_PATH"), "data/fronius.db"),
		BackupDir:     cmp.Or(getenv("BACKUP_DIR"), "data/backups"),
		ListenAddress: cmp.Or(getenv("LISTEN_ADDRESS"), "127.0.0.1:8080"),
	}, nil
}
