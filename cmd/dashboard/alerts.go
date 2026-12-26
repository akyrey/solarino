package main

import (
	"context"
	"errors"

	"github.com/akyrey/solarino/internal/alert"
	"github.com/akyrey/solarino/internal/config"
)

// newNotifier returns nil if notifications are not configured.
func newNotifier(settings config.HomeAssistant) (alert.Notifier, error) {
	if settings == (config.HomeAssistant{}) {
		return nil, nil
	}
	// Returned separately, because a nil *HomeAssistant in the interface would not equal nil.
	notifier, err := alert.NewHomeAssistant(settings.URL, settings.Token, settings.NotifyService)
	if err != nil {
		return nil, err
	}
	return notifier, nil
}

// sendTestAlert sends one notification, to check the Home Assistant settings.
func sendTestAlert(ctx context.Context, getenv func(string) string) error {
	settings, err := config.Load(getenv)
	if err != nil {
		return err
	}
	notifier, err := newNotifier(settings.HomeAssistant)
	if err != nil {
		return err
	}
	if notifier == nil {
		return errors.New("notifications are not configured, see .env.example")
	}
	return notifier.Notify(ctx, "Solarino", "Test: alerts will arrive here.")
}
