package main

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"time"

	"github.com/akyrey/solarino/internal/config"
)

const healthTimeout = 4 * time.Second

// checkHealth asks the running dashboard whether it works. The container image has no other tool for this.
func checkHealth(ctx context.Context, getenv func(string) string) error {
	settings, err := config.Load(getenv)
	if err != nil {
		return err
	}
	_, port, err := net.SplitHostPort(settings.ListenAddress)
	if err != nil {
		return fmt.Errorf("listen address: %w", err)
	}
	ctx, cancel := context.WithTimeout(ctx, healthTimeout)
	defer cancel()
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://"+net.JoinHostPort("127.0.0.1", port)+"/healthz", nil)
	if err != nil {
		return err
	}
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		return err
	}
	defer func() { _ = response.Body.Close() }()
	if response.StatusCode != http.StatusOK {
		return fmt.Errorf("the dashboard answered HTTP %d", response.StatusCode)
	}
	return nil
}
