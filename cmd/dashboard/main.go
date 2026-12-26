// Command dashboard collects data from the inverter and stores it.
package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	_ "time/tzdata"

	"fronius-dashboard/internal/collector"
	"fronius-dashboard/internal/config"
	"fronius-dashboard/internal/fronius"
	"fronius-dashboard/internal/store"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := run(ctx, os.Getenv, os.Stderr); err != nil {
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

	log := slog.New(slog.NewTextHandler(logs, nil))
	log.Info("collecting", "since", settings.StartDate.Format("2006-01-02"), "database", settings.DatabasePath)
	collector.New(client, database, collector.Config{
		StartDate: settings.StartDate,
		BackupDir: settings.BackupDir,
	}, log).Run(ctx)
	log.Info("stopped")
	return nil
}
