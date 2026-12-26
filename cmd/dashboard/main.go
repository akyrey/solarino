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

	"fronius-dashboard/internal/collector"
	"fronius-dashboard/internal/config"
	"fronius-dashboard/internal/fronius"
	"fronius-dashboard/internal/httpapi"
	"fronius-dashboard/internal/store"
	"fronius-dashboard/web"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	command := func() error { return run(ctx, os.Getenv, os.Stderr) }
	if len(os.Args) == 2 && os.Args[1] == "healthcheck" {
		command = func() error { return checkHealth(ctx, os.Getenv) }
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
	}
	log.Info("starting", "address", settings.ListenAddress, "since", settings.StartDate.Format(time.DateOnly),
		"database", settings.DatabasePath)

	// If the web server fails, the collector stops too, so the whole program can be restarted.
	ctx, stop := context.WithCancel(ctx)
	defer stop()
	var wg sync.WaitGroup
	wg.Go(func() { collect.Run(ctx) })
	err = httpapi.Serve(ctx, settings.ListenAddress, server.Handler())
	stop()
	wg.Wait()
	log.Info("stopped")
	return err
}
