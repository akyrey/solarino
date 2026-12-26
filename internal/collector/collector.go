// Package collector keeps the database up to date with the inverter.
package collector

import (
	"context"
	"log/slog"
	"sync"
	"sync/atomic"
	"time"

	"github.com/akyrey/solarino/internal/fronius"
	"github.com/akyrey/solarino/internal/store"
)

const (
	liveInterval   = 15 * time.Second
	peaksInterval  = 5 * time.Minute
	idleInterval   = time.Minute
	backupInterval = time.Hour
)

// Inverter is the part of the inverter client that the collector uses.
type Inverter interface {
	Live(ctx context.Context) (fronius.Live, error)
	Peaks(ctx context.Context) (fronius.Peaks, error)
	ArchiveDay(ctx context.Context, day time.Time) (fronius.ArchiveDay, error)
}

// Config holds the collector's settings.
type Config struct {
	// StartDate is midnight of the first day to collect, in the inverter's time zone.
	StartDate time.Time
	BackupDir string
}

// Collector downloads data from the inverter and stores it.
type Collector struct {
	inverter Inverter
	store    *store.Store
	config   Config
	log      *slog.Logger
	latest   atomic.Pointer[Snapshot]
}

// New returns a collector. Call Run to start it.
func New(inverter Inverter, s *store.Store, config Config, log *slog.Logger) *Collector {
	return &Collector{inverter: inverter, store: s, config: config, log: log}
}

// Run collects data until ctx is cancelled. Failures are logged and tried again later.
func (c *Collector) Run(ctx context.Context) {
	var wg sync.WaitGroup
	wg.Go(func() { c.watchLive(ctx) })
	wg.Go(func() { c.downloadArchive(ctx) })
	wg.Go(func() { every(ctx, backupInterval, c.backUp) })
	wg.Wait()
}

func (c *Collector) watchLive(ctx context.Context) {
	var lastPeaks time.Time
	every(ctx, liveInterval, func(ctx context.Context) {
		live, err := c.inverter.Live(ctx)
		if ctx.Err() != nil {
			return
		}
		if err != nil {
			c.log.Warn("live reading failed", "error", err)
		}
		status := statusOf(live, err, time.Now())
		c.remember(live, status)
		if err := c.store.RecordStatus(ctx, status); err != nil {
			c.log.Error("status not stored", "error", err)
		}

		isProducing := err == nil && live.PowerW != nil && *live.PowerW > 0
		if isProducing && time.Since(lastPeaks) >= peaksInterval {
			lastPeaks = time.Now()
			c.collectPeaks(ctx)
		}
	})
}

func (c *Collector) collectPeaks(ctx context.Context) {
	peaks, err := c.inverter.Peaks(ctx)
	if err != nil {
		c.log.Warn("peaks not read", "error", err)
		return
	}
	if err := c.store.SavePeaks(ctx, c.now(), peaks); err != nil {
		c.log.Error("peaks not stored", "error", err)
	}
}

func (c *Collector) backUp(ctx context.Context) {
	created, err := c.store.Backup(ctx, c.config.BackupDir, c.now())
	if err != nil {
		c.log.Error("backup failed", "error", err)
	}
	if created {
		c.log.Info("backup created")
	}
}

// now returns the current time in the inverter's time zone.
func (c *Collector) now() time.Time { return time.Now().In(c.config.StartDate.Location()) }

// every runs work immediately and then at each interval, until ctx is cancelled.
func every(ctx context.Context, interval time.Duration, work func(context.Context)) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for ctx.Err() == nil {
		work(ctx)
		select {
		case <-ticker.C:
		case <-ctx.Done():
		}
	}
}
