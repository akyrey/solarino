package fronius

import (
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

type call struct {
	path       string
	query      map[string][]string
	start, end time.Time
}

// fakeInverter answers requests in order, repeating its last reply, and records when they ran.
type fakeInverter struct {
	mu       sync.Mutex
	replies  []reply
	calls    []call
	latency  time.Duration
	inFlight int
	overlaps int
}

type reply struct {
	status int
	body   string
	err    error
}

func (f *fakeInverter) RoundTrip(r *http.Request) (*http.Response, error) {
	f.mu.Lock()
	index := min(len(f.calls), len(f.replies)-1)
	answer := f.replies[index]
	position := len(f.calls)
	f.calls = append(f.calls, call{path: r.URL.Path, query: r.URL.Query(), start: time.Now()})
	f.inFlight++
	if f.inFlight > 1 {
		f.overlaps++
	}
	f.mu.Unlock()

	time.Sleep(f.latency)

	f.mu.Lock()
	defer f.mu.Unlock()
	f.inFlight--
	f.calls[position].end = time.Now()
	if answer.err != nil {
		return nil, answer.err
	}
	return &http.Response{
		StatusCode: answer.status,
		Header:     http.Header{},
		Body:       io.NopCloser(strings.NewReader(answer.body)),
		Request:    r,
	}, nil
}

var errConnection = errors.New("connection reset")

func fixture(t *testing.T, name string) reply {
	t.Helper()
	body, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	return reply{status: http.StatusOK, body: string(body)}
}

func statusReply(code string) reply {
	return reply{status: http.StatusOK, body: `{"Body":{"Data":{}},"Head":{"Status":{"Code":` + code +
		`,"Reason":"device said no","UserMessage":""},"Timestamp":"2026-12-26T16:00:00+01:00"}}`}
}

func newTestClient(t *testing.T, replies ...reply) (*Client, *fakeInverter) {
	t.Helper()
	fake := &fakeInverter{replies: replies}
	client, err := NewClient("http://inverter.test", fake)
	if err != nil {
		t.Fatal(err)
	}
	return client, fake
}

func wantValue(t *testing.T, name string, got *float64, want float64) {
	t.Helper()
	if got == nil {
		t.Errorf("%s is missing, want %v", name, want)
		return
	}
	if diff := *got - want; diff > 0.01 || diff < -0.01 {
		t.Errorf("%s = %v, want %v", name, *got, want)
	}
}

func wantCode(t *testing.T, name string, got *int, want int) {
	t.Helper()
	if got == nil || *got != want {
		t.Errorf("%s = %v, want %d", name, got, want)
	}
}

func date(t *testing.T, value string) time.Time {
	t.Helper()
	rome, err := time.LoadLocation("Europe/Rome")
	if err != nil {
		t.Fatal(err)
	}
	day, err := time.ParseInLocation(time.DateOnly, value, rome)
	if err != nil {
		t.Fatal(err)
	}
	return day
}
