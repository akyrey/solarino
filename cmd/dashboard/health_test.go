package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestCheckHealth(t *testing.T) {
	status := http.StatusOK
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(status) }))
	defer server.Close()
	settings := map[string]string{
		"INVERTER_URL": "http://inverter.test", "START_DATE": "2026-12-01",
		"LISTEN_ADDRESS": strings.TrimPrefix(server.URL, "http://"),
	}
	getenv := func(name string) string { return settings[name] }

	if err := checkHealth(t.Context(), getenv); err != nil {
		t.Errorf("healthy: %v", err)
	}
	status = http.StatusInternalServerError
	if err := checkHealth(t.Context(), getenv); err == nil {
		t.Error("a failing dashboard counts as healthy")
	}
}
