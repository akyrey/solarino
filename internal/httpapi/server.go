// Package httpapi serves the dashboard's JSON API and web app.
package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/akyrey/solarino/internal/collector"
	"github.com/akyrey/solarino/internal/store"
)

const contentPolicy = "default-src 'self'; frame-ancestors 'none'; base-uri 'none'; form-action 'self'"

// Server answers the dashboard's requests. It has no login: only a proxy that checks users may reach it.
type Server struct {
	// Store is the application's database.
	Store *store.Store
	// Latest returns the present live snapshot.
	Latest func() collector.Snapshot
	// StartDate is midnight of the first collected day, in the inverter's time zone.
	StartDate time.Time
	// App holds the built web app.
	App fs.FS
	// SendsAlerts tells whether alerts reach a phone, or are only listed.
	SendsAlerts bool
	Log         *slog.Logger
}

// Handler returns the handler for all requests.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", s.health)
	mux.HandleFunc("GET /api/live", s.live)
	mux.HandleFunc("GET /api/readings", s.answer(s.readings))
	mux.HandleFunc("GET /api/summary", s.answer(s.summary))
	mux.HandleFunc("GET /api/events", s.answer(s.events))
	mux.HandleFunc("GET /api/status", s.answer(s.status))
	mux.HandleFunc("GET /api/reports", s.answer(s.report))
	mux.HandleFunc("GET /api/reports.csv", s.reportCSV)
	mux.HandleFunc("GET /api/reports.pdf", s.reportPDF)
	mux.HandleFunc("GET /api/tariffs", s.answer(s.tariffs))
	mux.HandleFunc("PUT /api/tariffs/{day}", s.answer(s.saveTariff))
	mux.HandleFunc("DELETE /api/tariffs/{day}", s.answer(s.deleteTariff))
	mux.HandleFunc("/api/", func(w http.ResponseWriter, _ *http.Request) {
		s.fail(w, &requestError{http.StatusNotFound, "There is nothing at this address."})
	})
	mux.Handle("/", s.app())
	return secure(http.NewCrossOriginProtection().Handler(mux))
}

// requestError is a problem the user can understand and fix.
type requestError struct {
	status  int
	message string
}

func (e *requestError) Error() string { return e.message }

func invalid(message string) error { return &requestError{http.StatusBadRequest, message} }

type response struct {
	Data  any     `json:"data"`
	Error *string `json:"error"`
}

func (s *Server) answer(handle func(*http.Request) (any, error)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		data, err := handle(r)
		if err != nil {
			s.fail(w, err)
			return
		}
		s.write(w, http.StatusOK, response{Data: data})
	}
}

func (s *Server) fail(w http.ResponseWriter, err error) {
	status, message := http.StatusInternalServerError, "Something went wrong on the server. Please try again."
	if problem, ok := errors.AsType[*requestError](err); ok {
		status, message = problem.status, problem.message
	} else if !errors.Is(err, context.Canceled) {
		s.Log.Error("request failed", "error", err)
	}
	s.write(w, status, response{Error: &message})
}

func (s *Server) write(w http.ResponseWriter, status int, body response) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(body); err != nil {
		s.Log.Debug("response not sent", "error", err)
	}
}

func (s *Server) health(w http.ResponseWriter, r *http.Request) {
	if err := s.Store.Ping(r.Context()); err != nil {
		s.fail(w, err)
		return
	}
	s.write(w, http.StatusOK, response{Data: "ok"})
}

// app serves the web app. Files with a hash in their name never change, everything else is rechecked.
func (s *Server) app() http.Handler {
	files := http.FileServerFS(s.App)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		cache := "no-cache"
		if strings.HasPrefix(r.URL.Path, "/assets/") {
			cache = "public, max-age=31536000, immutable"
		}
		w.Header().Set("Cache-Control", cache)
		files.ServeHTTP(w, r)
	})
}

func secure(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		header := w.Header()
		header.Set("Content-Security-Policy", contentPolicy)
		header.Set("X-Content-Type-Options", "nosniff")
		header.Set("Referrer-Policy", "same-origin")
		next.ServeHTTP(w, r)
	})
}
