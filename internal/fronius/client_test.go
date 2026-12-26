package fronius

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"
)

func TestNewClientRejectsUnusableAddresses(t *testing.T) {
	for _, address := range []string{"", "inverter.lan", "ftp://inverter.lan", "http://", "http://http://inverter.lan"} {
		if _, err := NewClient(address, nil); err == nil {
			t.Errorf("NewClient(%q) succeeded, want an error", address)
		}
	}
}

func TestLiveRequestsNeverOverlapAndStayFourSecondsApart(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		client, fake := newTestClient(t, fixture(t, "live_producing.json"))
		fake.latency = time.Second

		var wg sync.WaitGroup
		for range 4 {
			wg.Go(func() {
				if _, err := client.Live(t.Context()); err != nil {
					t.Error(err)
				}
			})
		}
		wg.Wait()

		if fake.overlaps != 0 {
			t.Errorf("%d requests overlapped", fake.overlaps)
		}
		assertGaps(t, fake.calls, 4*time.Second)
	})
}

func TestArchiveRequestsStayTwoMinutesApart(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		client, fake := newTestClient(t, fixture(t, "archive_day.json"))
		fake.latency = 6 * time.Second

		for range 3 {
			if _, err := client.ArchiveDay(t.Context(), date(t, "2026-12-25")); err != nil {
				t.Fatal(err)
			}
		}

		assertGaps(t, fake.calls, 120*time.Second)
	})
}

func TestArchiveRetriesStayTwoMinutesApart(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		client, fake := newTestClient(t, reply{err: errConnection}, fixture(t, "archive_day.json"))

		if _, err := client.ArchiveDay(t.Context(), date(t, "2026-12-25")); err != nil {
			t.Fatal(err)
		}

		if len(fake.calls) != 2 {
			t.Fatalf("sent %d requests, want 2", len(fake.calls))
		}
		assertGaps(t, fake.calls, 120*time.Second)
	})
}

func TestLiveRequestsContinueWhileArchiveWaits(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		client, _ := newTestClient(t, fixture(t, "archive_day.json"), fixture(t, "live_producing.json"),
			fixture(t, "archive_day.json"))
		if _, err := client.ArchiveDay(t.Context(), date(t, "2026-12-25")); err != nil {
			t.Fatal(err)
		}
		done := make(chan error, 1)
		go func() {
			_, err := client.ArchiveDay(t.Context(), date(t, "2026-12-25"))
			done <- err
		}()
		synctest.Wait()

		started := time.Now()
		if _, err := client.Live(t.Context()); err != nil {
			t.Fatal(err)
		}

		if waited := time.Since(started); waited > 4*time.Second {
			t.Errorf("live request waited %v behind an archive request", waited)
		}
		if err := <-done; err != nil {
			t.Error(err)
		}
	})
}

func TestCancelledRequestDoesNotBlockTheQueue(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		client, fake := newTestClient(t, fixture(t, "live_producing.json"))
		if _, err := client.Live(t.Context()); err != nil {
			t.Fatal(err)
		}
		ctx, cancel := context.WithTimeout(t.Context(), time.Second)
		defer cancel()

		_, err := client.Live(ctx)

		if !errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("got %v, want a deadline error", err)
		}
		if _, err := client.Live(t.Context()); err != nil {
			t.Fatal(err)
		}
		if len(fake.calls) != 2 {
			t.Errorf("sent %d requests, want 2", len(fake.calls))
		}
	})
}

func TestTemporaryFailuresAreRetriedWithinTheRateLimit(t *testing.T) {
	failures := map[string]reply{
		"bad gateway":        {status: http.StatusBadGateway, body: "Bad Gateway"},
		"connection error":   {err: errConnection},
		"device bus timeout": statusReply("8"),
	}
	for name, failure := range failures {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				client, fake := newTestClient(t, failure, fixture(t, "live_producing.json"))

				if _, err := client.Live(t.Context()); err != nil {
					t.Fatal(err)
				}

				if len(fake.calls) != 2 {
					t.Fatalf("sent %d requests, want 2", len(fake.calls))
				}
				assertGaps(t, fake.calls, 4*time.Second)
			})
		})
	}
}

func TestGivesUpAfterThreeAttempts(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		client, fake := newTestClient(t, reply{err: errConnection})

		_, err := client.Live(t.Context())

		if !errors.Is(err, errConnection) {
			t.Errorf("got %v, want the connection error", err)
		}
		if len(fake.calls) != 3 {
			t.Errorf("sent %d requests, want 3", len(fake.calls))
		}
	})
}

func TestPermanentFailuresAreNotRetried(t *testing.T) {
	failures := map[string]reply{
		"not found":          {status: http.StatusNotFound, body: "missing"},
		"device unavailable": statusReply("12"),
		"malformed":          {status: http.StatusOK, body: "<html>"},
		"no header":          {status: http.StatusOK, body: "{}"},
		"no timestamp":       {status: http.StatusOK, body: `{"Body":{"Data":{}},"Head":{"Status":{"Code":0}}}`},
		"too large":          {status: http.StatusOK, body: strings.Repeat(" ", maxResponseBytes+1)},
	}
	for name, failure := range failures {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				client, fake := newTestClient(t, failure)

				if _, err := client.Live(t.Context()); err == nil {
					t.Error("got no error")
				}

				if len(fake.calls) != 1 {
					t.Errorf("sent %d requests, want 1", len(fake.calls))
				}
			})
		})
	}
}

func TestDeviceErrorsKeepTheirCode(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		client, _ := newTestClient(t, statusReply("12"))

		_, err := client.Live(t.Context())

		var status *StatusError
		if !errors.As(err, &status) || status.Code != StatusDeviceNotAvailable {
			t.Errorf("got %v, want status %d", err, StatusDeviceNotAvailable)
		}
	})
}

func assertGaps(t *testing.T, calls []call, want time.Duration) {
	t.Helper()
	for i := 1; i < len(calls); i++ {
		if gap := calls[i].start.Sub(calls[i-1].end); gap < want {
			t.Errorf("request %d started %v after the previous one ended, want at least %v", i, gap, want)
		}
	}
}
