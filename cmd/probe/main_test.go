package main

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRunPrintsLiveValuesAndArchive(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		name := "live_dusk.json"
		if strings.HasSuffix(r.URL.Path, "GetArchiveData.cgi") {
			name = "archive_day.json"
		}
		body, err := os.ReadFile(filepath.Join("..", "..", "internal", "fronius", "testdata", name))
		if err != nil {
			t.Error(err)
		}
		_, _ = w.Write(body)
	}))
	defer server.Close()
	var out strings.Builder

	err := run(t.Context(), []string{"-day", "2026-12-25"}, server.URL, &out)

	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"status 3, error 306", "Power             not reported", "288 readings, 6804 Wh", "1946 W"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("output lacks %q:\n%s", want, out.String())
		}
	}
}

func TestRunRejectsBadInput(t *testing.T) {
	cases := map[string]struct {
		args    []string
		address string
		want    string
	}{
		"no address":  {nil, "", "set INVERTER_URL"},
		"bad address": {nil, "inverter", "must look like"},
		"bad day":     {[]string{"-day", "yesterday"}, "http://inverter.test", "-day must look like"},
		"bad flag":    {[]string{"-nope"}, "http://inverter.test", "not defined: -nope"},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			err := run(t.Context(), c.args, c.address, &strings.Builder{})

			if err == nil || !strings.Contains(err.Error(), c.want) {
				t.Errorf("got %v, want an error containing %q", err, c.want)
			}
		})
	}
}
