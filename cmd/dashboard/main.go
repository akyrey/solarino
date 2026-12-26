// Command dashboard collects data from the inverter, stores it and serves the dashboard.
package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"
	_ "time/tzdata"

	"github.com/akyrey/solarino/internal/alert"
	"github.com/akyrey/solarino/internal/collector"
	"github.com/akyrey/solarino/internal/config"
	"github.com/akyrey/solarino/internal/fronius"
	"github.com/akyrey/solarino/internal/httpapi"
	"github.com/akyrey/solarino/internal/store"
	"github.com/akyrey/solarino/web"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	command := func() error { return run(ctx, os.Getenv, os.Stderr) }
	if len(os.Args) > 1 {
		switch os.Args[1] {
		case "healthcheck":
			command = func() error { return checkHealth(ctx, os.Getenv) }
		case "test-alert":
			command = func() error { return sendTestAlert(ctx, os.Getenv) }
		default:
			command = func() error { return fmt.Errorf("unknown command %q", os.Args[1]) }
		}
	}
	if err := command(); err != nil {
		fmt.Fprintln(os.Stderr, "dashboard:", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, getenv func(string) string, logs io.Writer) (err error) {
	settings, err := config.Load(getenv)
	if err != nil {
		return err
	}
	client, err := fronius.NewClient(settings.InverterURL, nil)
	if err != nil {
		return err
	}
	notifier, err := newNotifier(settings.HomeAssistant)
	if err != nil {
		return err
	}
	database, err := store.Open(ctx, settings.DatabasePath)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, database.Close()) }()

	app, err := web.App()
	if err != nil {
		return err
	}

	log := slog.New(slog.NewTextHandler(logs, nil))
	collect := collector.New(client, database, collector.Config{
		StartDate: settings.StartDate,
		BackupDir: settings.BackupDir,
	}, log)
	server := httpapi.Server{
		Store: database, Latest: collect.Latest, StartDate: settings.StartDate, App: app, Log: log,
		SendsAlerts: notifier != nil,
	}
	watcher := alert.Watcher{
		Store: database, Latest: collect.Latest, Notifier: notifier, StartDate: settings.StartDate, Log: log,
		Place: alert.Location{Latitude: settings.Latitude, Longitude: settings.Longitude},
	}
	log.Info("starting", "address", settings.ListenAddress, "since", settings.StartDate.Format(time.DateOnly),
		"database", settings.DatabasePath, "notifications", notifier != nil)

	// If the web server fails, the collector stops too, so the whole program can be restarted.
	ctx, stop := context.WithCancel(ctx)
	defer stop()
	var wg sync.WaitGroup
	wg.Go(func() { collect.Run(ctx) })
	wg.Go(func() { watcher.Run(ctx) })
	err = httpapi.Serve(ctx, settings.ListenAddress, server.Handler())
	stop()
	wg.Wait()
	log.Info("stopped")
	return err
}
