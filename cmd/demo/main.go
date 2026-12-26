// Command demo serves the dashboard with invented data, for development and browser tests.
// It never contacts an inverter.
package main

import (
	"context"
	"flag"
	"fmt"
	"log/slog"
	"math"
	"os"
	"os/signal"
	"path/filepath"
	"time"
	_ "time/tzdata"

	"github.com/akyrey/solarino/internal/collector"
	"github.com/akyrey/solarino/internal/config"
	"github.com/akyrey/solarino/internal/fronius"
	"github.com/akyrey/solarino/internal/httpapi"
	"github.com/akyrey/solarino/internal/store"
	"github.com/akyrey/solarino/web"
)

const (
	demoDays = 430
	interval = 5 * time.Minute
)

func main() {
	address := flag.String("address", "127.0.0.1:8090", "where to serve the demo")
	flag.Parse()
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	if err := run(ctx, *address); err != nil {
		fmt.Fprintln(os.Stderr, "demo:", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, address string) error {
	zone, err := time.LoadLocation(config.TimeZone)
	if err != nil {
		return err
	}
	dir, err := os.MkdirTemp("", "solarino-demo")
	if err != nil {
		return err
	}
	defer func() { _ = os.RemoveAll(dir) }()
	database, err := store.Open(ctx, filepath.Join(dir, "demo.db"))
	if err != nil {
		return err
	}
	defer func() { _ = database.Close() }()

	now := time.Now().In(zone)
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, zone)
	start := today.AddDate(0, 0, -demoDays)
	if err := fill(ctx, database, start, now); err != nil {
		return err
	}
	if err := database.SaveTariff(ctx, store.Tariff{ValidFrom: start, MicroEuros: 250_000}); err != nil {
		return err
	}
	if err := addAlerts(ctx, database, today); err != nil {
		return err
	}
	app, err := web.App()
	if err != nil {
		return err
	}
	server := httpapi.Server{
		Store: database, Latest: liveNow, StartDate: start, App: app, Log: slog.New(slog.DiscardHandler),
	}
	fmt.Println("Demo with invented data at http://" + address)
	return httpapi.Serve(ctx, address, server.Handler())
}

func addAlerts(ctx context.Context, database *store.Store, today time.Time) error {
	opened := today.AddDate(0, 0, -20).Add(11 * time.Hour)
	if err := database.OpenAlert(ctx, "contact", "The inverter has not answered for 30 minutes, although it is day.", opened); err != nil {
		return err
	}
	alerts, err := database.OpenAlerts(ctx)
	if err != nil {
		return err
	}
	for _, a := range alerts {
		if err := database.CloseAlert(ctx, a.ID, opened.Add(95*time.Minute)); err != nil {
			return err
		}
	}
	return database.OpenAlert(ctx, "balance", "For 3 days, input 2 has delivered less than usual compared to the other input. "+
		"Check its panels for shade, dirt or damage.", today.Add(-12*time.Hour))
}

func fill(ctx context.Context, database *store.Store, start, now time.Time) error {
	for day := start; !day.After(now); day = store.NextMidnight(day) {
		var archive fronius.ArchiveDay
		for at := day; at.Before(store.NextMidnight(day)) && at.Before(now); at = at.Add(interval) {
			archive.Readings = append(archive.Readings, reading(at, day))
		}
		if day.Day() == 14 {
			archive.Events = []fronius.Event{{Time: day.Add(13 * time.Hour), Kind: fronius.KindEvent, Code: 3,
				Description: "Power limitation 20%"}}
		}
		state := store.DayState{AttemptedAt: now, Complete: store.NextMidnight(day).Before(now)}
		if err := database.SaveArchive(ctx, day, archive, state); err != nil {
			return err
		}
	}
	return nil
}

// reading invents one entry: a bell-shaped day that is longer and stronger in summer, with passing clouds.
func reading(at, day time.Time) fronius.Reading {
	season := math.Cos(2 * math.Pi * float64(day.YearDay()-172) / 365)
	halfDay := 6 + 1.6*season
	hour := at.Sub(day).Hours() - 12.5
	weather := 0.55 + 0.45*math.Abs(math.Sin(float64(day.YearDay())*1.7))
	power := 0.0
	if math.Abs(hour) < halfDay {
		cloud := 1 - 0.12*math.Abs(math.Sin(hour*5+float64(day.YearDay())))
		power = (3600 + 1500*season) * math.Pow(math.Cos(hour/halfDay*math.Pi/2), 1.4) * weather * cloud
	}
	seconds, energy, zero := interval.Seconds(), power*interval.Hours(), 0.0
	result := fronius.Reading{Time: at.UTC(), IntervalSeconds: &seconds, EnergyWh: &energy, PowerW: &power,
		DC1VoltageV: &zero, DC1CurrentA: &zero, DC2VoltageV: &zero, DC2CurrentA: &zero,
		ACVoltageV: &zero, ACCurrentA: &zero, TemperatureC: &zero}
	if power < 1 {
		return result
	}
	dc1, dc2 := 340+8*math.Sin(hour), 332+8*math.Cos(hour)
	current1, current2 := power*0.6/dc1, power*0.42/dc2
	ac := 231 + 5*math.Sin(hour*2)
	acCurrent, temperature := power/ac, 26+power/130
	result.DC1VoltageV, result.DC1CurrentA = &dc1, &current1
	result.DC2VoltageV, result.DC2CurrentA = &dc2, &current2
	result.ACVoltageV, result.ACCurrentA, result.TemperatureC = &ac, &acCurrent, &temperature
	return result
}

func liveNow() collector.Snapshot {
	number := func(value float64) *float64 { return &value }
	status, noError := 7, 0
	now := time.Now()
	return collector.Snapshot{CheckedAt: now, State: store.StateOnline, Live: &fronius.Live{
		Time: now, StatusCode: &status, ErrorCode: &noError, PowerW: number(3240), ACVoltageV: number(232.4),
		ACCurrentA: number(13.9), FrequencyHz: number(50.01), DCVoltageV: number(342), DCCurrentA: number(5.7),
		DayEnergyWh: number(14820), TotalEnergyWh: number(82_400_000),
	}}
}
