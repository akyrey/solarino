package fronius

import (
	"context"
	"time"
)

// gate lets one caller through at a time and keeps a minimum pause between callers.
type gate struct {
	slot    chan struct{}
	pause   time.Duration
	lastEnd time.Time
}

func newGate(pause time.Duration) *gate {
	return &gate{slot: make(chan struct{}, 1), pause: pause}
}

// enter waits for its turn. The caller must call the returned function when its request has ended.
func (g *gate) enter(ctx context.Context) (func(), error) {
	select {
	case g.slot <- struct{}{}:
	case <-ctx.Done():
		return nil, ctx.Err()
	}

	if err := sleep(ctx, g.remainingPause()); err != nil {
		<-g.slot
		return nil, err
	}
	return func() {
		g.lastEnd = time.Now()
		<-g.slot
	}, nil
}

func (g *gate) remainingPause() time.Duration {
	if g.lastEnd.IsZero() {
		return 0
	}
	return g.pause - time.Since(g.lastEnd)
}

func sleep(ctx context.Context, duration time.Duration) error {
	if duration <= 0 {
		return ctx.Err()
	}
	timer := time.NewTimer(duration)
	defer timer.Stop()
	select {
	case <-timer.C:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}
