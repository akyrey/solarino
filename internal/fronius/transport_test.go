package fronius

import (
	"bufio"
	"context"
	"fmt"
	"net"
	"net/http"
	"testing"
	"testing/synctest"
)

// Go resends a GET by itself when a reused connection is dropped, which would bypass the rate limits.
func TestDroppedConnectionIsNotResentOutsideTheRateLimit(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		body := fixture(t, "live_producing.json").body
		requests := make(chan struct{}, 10)
		transport := newTransport()
		transport.DialContext = func(context.Context, string, string) (net.Conn, error) {
			device, client := net.Pipe()
			go answerOnceThenDrop(device, body, requests)
			return client, nil
		}
		client, err := NewClient("http://inverter.test", transport)
		if err != nil {
			t.Fatal(err)
		}

		for range 2 {
			if _, err := client.Live(t.Context()); err != nil {
				t.Fatal(err)
			}
		}

		if got := len(requests); got != 2 {
			t.Errorf("the inverter received %d requests, want 2", got)
		}
	})
}

func answerOnceThenDrop(device net.Conn, body string, requests chan<- struct{}) {
	defer func() { _ = device.Close() }()
	reader := bufio.NewReader(device)
	if _, err := http.ReadRequest(reader); err != nil {
		return
	}
	requests <- struct{}{}
	_, _ = fmt.Fprintf(device, "HTTP/1.1 200 OK\r\nContent-Length: %d\r\n\r\n%s", len(body), body)
	if _, err := http.ReadRequest(reader); err == nil {
		requests <- struct{}{}
	}
}
