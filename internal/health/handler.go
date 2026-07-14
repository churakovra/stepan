package health

import (
	"context"
	"net/http"
	"time"
)

type Checker interface {
	Ping(context.Context) error
}

func NewHandler(checker Checker, timeout time.Duration) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /livez", func(w http.ResponseWriter, _ *http.Request) {
		respond(w, http.StatusOK, "ok\n")
	})
	mux.HandleFunc("HEAD /livez", func(w http.ResponseWriter, _ *http.Request) {
		respond(w, http.StatusOK, "")
	})
	mux.HandleFunc("GET /readyz", readyHandler(checker, timeout))
	mux.HandleFunc("HEAD /readyz", readyHandler(checker, timeout))
	return mux
}

func readyHandler(checker Checker, timeout time.Duration) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), timeout)
		defer cancel()
		if err := checker.Ping(ctx); err != nil {
			respond(w, http.StatusServiceUnavailable, "not ready\n")
			return
		}
		respond(w, http.StatusOK, "ok\n")
	}
}

func respond(w http.ResponseWriter, status int, body string) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(status)
	if body != "" {
		_, _ = w.Write([]byte(body))
	}
}
