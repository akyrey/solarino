// Package fronius reads data from a Fronius inverter through the Solar API V1 of its Datamanager.
package fronius

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"time"
)

const (
	// ArchivePause is the pause the inverter needs between archive requests (manual, section 2.6).
	// Client enforces it, but cannot know about requests made before it was created.
	ArchivePause = 120 * time.Second
	// The same section requires this pause between any two requests.
	requestPause = 4 * time.Second

	attemptTimeout   = 30 * time.Second
	maxAttempts      = 3
	maxResponseBytes = 8 << 20

	apiPath = "solar_api/v1"
)

// Client reads one inverter. It is safe for concurrent use and keeps all requests within the
// inverter's rate limits, so a program should share a single Client per inverter.
type Client struct {
	baseURL  *url.URL
	http     *http.Client
	requests *gate
	archive  *gate
}

// NewClient returns a client for the inverter at baseURL, for example "http://192.168.1.50".
// A nil transport uses the default one. A custom transport must not resend requests by itself.
func NewClient(baseURL string, transport http.RoundTripper) (*Client, error) {
	parsed, err := url.Parse(baseURL)
	if err != nil {
		return nil, fmt.Errorf("inverter address: %w", err)
	}
	isHTTP := parsed.Scheme == "http" || parsed.Scheme == "https"
	if !isHTTP || parsed.Hostname() == "" || (parsed.Path != "" && parsed.Path != "/") {
		return nil, fmt.Errorf("inverter address %q must look like http://192.168.1.50", baseURL)
	}
	if transport == nil {
		transport = newTransport()
	}
	return &Client{
		baseURL: parsed,
		http: &http.Client{
			Transport: transport,
			// The API never redirects. A redirect means something else answered, such as a login page.
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		},
		requests: newGate(requestPause),
		archive:  newGate(ArchivePause),
	}, nil
}

// newTransport opens a new connection for every request. On a reused connection, Go may resend a
// request by itself, which would bypass the rate limits.
func newTransport() *http.Transport {
	return &http.Transport{DisableKeepAlives: true}
}

// envelope is the structure shared by all Solar API responses.
type envelope struct {
	Body struct {
		Data json.RawMessage
	}
	Head *struct {
		Status    StatusError
		Timestamp time.Time
	}
}

// get requests an endpoint and decodes its data into target. It returns the inverter's response time.
func (c *Client) get(ctx context.Context, endpoint string, query url.Values, target any, extra ...*gate) (time.Time, error) {
	var lastErr error
	for range maxAttempts {
		response, err := c.attempt(ctx, endpoint, query, extra)
		if err == nil {
			if err := json.Unmarshal(response.Body.Data, target); err != nil {
				return time.Time{}, fmt.Errorf("%s: unexpected data: %w", endpoint, err)
			}
			return response.Head.Timestamp, nil
		}
		lastErr = err
		if ctx.Err() != nil || !isTemporary(err) {
			break
		}
	}
	return time.Time{}, fmt.Errorf("%s: %w", endpoint, lastErr)
}

func (c *Client) attempt(ctx context.Context, endpoint string, query url.Values, extra []*gate) (*envelope, error) {
	// The shared gate comes last, so waiting for the long archive pause never blocks live requests.
	for _, g := range append(extra[:len(extra):len(extra)], c.requests) {
		leave, err := g.enter(ctx)
		if err != nil {
			return nil, err
		}
		defer leave()
	}

	ctx, cancel := context.WithTimeout(ctx, attemptTimeout)
	defer cancel()
	address := c.baseURL.JoinPath(apiPath, endpoint)
	address.RawQuery = query.Encode()
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, address.String(), nil)
	if err != nil {
		return nil, err
	}
	response, err := c.http.Do(request)
	if err != nil {
		return nil, &temporaryError{err}
	}
	defer func() { _ = response.Body.Close() }()
	return decode(response)
}

func decode(response *http.Response) (*envelope, error) {
	if response.StatusCode != http.StatusOK {
		err := fmt.Errorf("inverter answered HTTP %d", response.StatusCode)
		if response.StatusCode >= http.StatusInternalServerError {
			return nil, &temporaryError{err}
		}
		return nil, err
	}

	body, err := io.ReadAll(io.LimitReader(response.Body, maxResponseBytes+1))
	if err != nil {
		return nil, &temporaryError{fmt.Errorf("read response: %w", err)}
	}
	if len(body) > maxResponseBytes {
		return nil, errors.New("response is too large")
	}

	var result envelope
	if err := json.Unmarshal(body, &result); err != nil {
		return nil, fmt.Errorf("response is not valid: %w", err)
	}
	if result.Head == nil {
		return nil, errors.New("response has no header")
	}
	if status := result.Head.Status; status.Code != 0 {
		return nil, &status
	}
	if result.Head.Timestamp.IsZero() {
		return nil, errors.New("response has no timestamp")
	}
	return &result, nil
}
