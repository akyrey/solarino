package alert

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"time"
)

const notifyTimeout = 15 * time.Second

var serviceName = regexp.MustCompile(`^[a-z0-9_]+$`)

// HomeAssistant sends messages through a Home Assistant notify service.
type HomeAssistant struct {
	address string
	token   string
	client  *http.Client
}

// NewHomeAssistant returns a notifier for the service, for example "mobile_app_phone".
func NewHomeAssistant(baseURL, token, service string) (*HomeAssistant, error) {
	parsed, err := url.Parse(baseURL)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Hostname() == "" {
		return nil, errors.New("HOME_ASSISTANT_URL must look like http://192.168.1.10:8123")
	}
	if !serviceName.MatchString(service) {
		return nil, errors.New("HOME_ASSISTANT_NOTIFY_SERVICE must be a name like mobile_app_phone, without \"notify.\"")
	}
	return &HomeAssistant{
		address: parsed.JoinPath("api/services/notify", service).String(),
		token:   token,
		client: &http.Client{
			Timeout: notifyTimeout,
			// Home Assistant does not redirect. Following one could hand the token to something else.
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		},
	}, nil
}

// Notify sends a message.
func (h *HomeAssistant) Notify(ctx context.Context, title, message string) error {
	body, err := json.Marshal(map[string]string{"title": title, "message": message})
	if err != nil {
		return err
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, h.address, bytes.NewReader(body))
	if err != nil {
		return err
	}
	request.Header.Set("Authorization", "Bearer "+h.token)
	request.Header.Set("Content-Type", "application/json")
	response, err := h.client.Do(request)
	if err != nil {
		return fmt.Errorf("home assistant: %w", err)
	}
	defer func() { _ = response.Body.Close() }()
	switch response.StatusCode {
	case http.StatusOK, http.StatusCreated:
		return nil
	case http.StatusUnauthorized:
		return errors.New("home assistant refused the token")
	default:
		return fmt.Errorf("home assistant answered HTTP %d", response.StatusCode)
	}
}
