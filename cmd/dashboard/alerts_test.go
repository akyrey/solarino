package main

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/akyrey/solarino/internal/config"
)

func TestTestAlert(t *testing.T) {
	requests := 0
	server := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { requests++ }))
	defer server.Close()
	values := map[string]string{"INVERTER_URL": "http://inverter.test", "START_DATE": "2026-12-01"}
	getenv := func(name string) string { return values[name] }

	if err := sendTestAlert(t.Context(), getenv); err == nil {
		t.Error("got no error without settings")
	}
	values["HOME_ASSISTANT_URL"], values["HOME_ASSISTANT_TOKEN"] = server.URL, "secret"
	values["HOME_ASSISTANT_NOTIFY_SERVICE"] = "mobile_app_phone"
	if err := sendTestAlert(t.Context(), getenv); err != nil || requests != 1 {
		t.Errorf("sent %d requests, error %v", requests, err)
	}
	values["HOME_ASSISTANT_NOTIFY_SERVICE"] = "notify.phone"
	if err := sendTestAlert(t.Context(), getenv); err == nil {
		t.Error("accepted a wrong service name")
	}
}

func TestWithoutSettingsThereIsNoNotifier(t *testing.T) {
	if notifier, err := newNotifier(config.HomeAssistant{}); notifier != nil || err != nil {
		t.Errorf("got %v, error %v", notifier, err)
	}
}
