// Package config reads the application's settings from environment variables.
package config

import (
	"cmp"
	"errors"
	"fmt"
	"math"
	"strconv"
	"time"
)

// TimeZone is the inverter's time zone. Days begin and end at midnight there.
const TimeZone = "Europe/Rome"

// Without a location, daylight is estimated for the middle of Italy.
const (
	defaultLatitude  = 42.5
	defaultLongitude = 12.5
)

// HomeAssistant holds what is needed to send notifications. It is empty if they are not wanted.
type HomeAssistant struct{ URL, Token, NotifyService string }

// Config holds the application's settings.
type Config struct {
	InverterURL  string
	StartDate    time.Time
	DatabasePath string
	BackupDir    string
	// ListenAddress is where the web server accepts connections.
	ListenAddress string
	// Latitude and Longitude are the place of the panels, in degrees north and east.
	Latitude, Longitude float64
	HomeAssistant       HomeAssistant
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
	latitude, longitude, err := location(getenv("LATITUDE"), getenv("LONGITUDE"))
	if err != nil {
		problems = append(problems, err)
	}
	home := HomeAssistant{getenv("HOME_ASSISTANT_URL"), getenv("HOME_ASSISTANT_TOKEN"), getenv("HOME_ASSISTANT_NOTIFY_SERVICE")}
	if home != (HomeAssistant{}) && (home.URL == "" || home.Token == "" || home.NotifyService == "") {
		problems = append(problems, errors.New(
			"set HOME_ASSISTANT_URL, HOME_ASSISTANT_TOKEN and HOME_ASSISTANT_NOTIFY_SERVICE together, or none of them"))
	}
	if len(problems) > 0 {
		return Config{}, errors.Join(problems...)
	}
	return Config{
		InverterURL:   inverterURL,
		StartDate:     startDate,
		DatabasePath:  cmp.Or(getenv("DATABASE_PATH"), "data/solarino.db"),
		BackupDir:     cmp.Or(getenv("BACKUP_DIR"), "data/backups"),
		ListenAddress: cmp.Or(getenv("LISTEN_ADDRESS"), "127.0.0.1:8080"),
		Latitude:      latitude,
		Longitude:     longitude,
		HomeAssistant: home,
	}, nil
}

func location(latitude, longitude string) (north, east float64, err error) {
	if latitude == "" && longitude == "" {
		return defaultLatitude, defaultLongitude, nil
	}
	north, northErr := strconv.ParseFloat(latitude, 64)
	east, eastErr := strconv.ParseFloat(longitude, 64)
	// Written so that NaN is refused too.
	if northErr != nil || eastErr != nil || !(math.Abs(north) <= 90) || !(math.Abs(east) <= 180) {
		return 0, 0, errors.New("LATITUDE and LONGITUDE must both be set, in degrees like 42.5 and 12.5")
	}
	return north, east, nil
}
