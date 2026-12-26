package collector

import (
	"time"

	"github.com/akyrey/solarino/internal/fronius"
	"github.com/akyrey/solarino/internal/store"
)

// Snapshot is the outcome of the latest live request.
type Snapshot struct {
	CheckedAt time.Time
	State     store.State
	// Live is the last successful reading, which is older than CheckedAt if the inverter stopped answering.
	Live *fronius.Live
}

// Latest returns the present snapshot. It is empty until the first request has finished.
func (c *Collector) Latest() Snapshot {
	if snapshot := c.latest.Load(); snapshot != nil {
		return *snapshot
	}
	return Snapshot{}
}

func (c *Collector) remember(live fronius.Live, status store.Status) {
	reading := c.Latest().Live
	if status.State == store.StateOnline {
		reading = &live
	}
	c.latest.Store(&Snapshot{CheckedAt: status.Time, State: status.State, Live: reading})
}
