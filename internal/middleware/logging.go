package middleware

import (
	"fmt"
	"net/http"
	"time"

	"github.com/rs/zerolog"
)

func RequestLogger(logger zerolog.Logger) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			start := time.Now()
			ww := &statusWriter{ResponseWriter: w, statusCode: http.StatusOK}
			next.ServeHTTP(ww, r)

			latency := time.Since(start)
			entry := logger.Info()
			if ww.statusCode >= 500 {
				entry = logger.Error()
			} else if ww.statusCode >= 400 {
				entry = logger.Warn()
			}

			entry.
				Str("request_id", RequestIDFromContext(r.Context())).
				Str("method", colorizeMethod(r.Method)).
				Str("path", r.URL.Path).
				Str("status", colorizeStatus(ww.statusCode)).
				Dur("latency", latency).
				Msg("request")
		})
	}
}

type statusWriter struct {
	http.ResponseWriter
	statusCode int
}

func (w *statusWriter) WriteHeader(code int) {
	w.statusCode = code
	w.ResponseWriter.WriteHeader(code)
}

func colorizeMethod(method string) string {
	switch method {
	case http.MethodGet:
		return fmt.Sprintf("\x1b[36m%s\x1b[0m", method)
	case http.MethodPost:
		return fmt.Sprintf("\x1b[32m%s\x1b[0m", method)
	case http.MethodPatch:
		return fmt.Sprintf("\x1b[33m%s\x1b[0m", method)
	case http.MethodDelete:
		return fmt.Sprintf("\x1b[31m%s\x1b[0m", method)
	default:
		return method
	}
}

func colorizeStatus(status int) string {
	if status >= 500 {
		return fmt.Sprintf("\x1b[31m%d\x1b[0m", status)
	}
	if status >= 400 {
		return fmt.Sprintf("\x1b[33m%d\x1b[0m", status)
	}
	return fmt.Sprintf("\x1b[32m%d\x1b[0m", status)
}
