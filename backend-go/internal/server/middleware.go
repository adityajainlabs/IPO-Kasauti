package server

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"log/slog"
	"net/http"
	"regexp"
	"runtime/debug"
	"time"

	"github.com/adityajainlabs/ipo-kasauti/backend-go/internal/apierr"
	"github.com/adityajainlabs/ipo-kasauti/backend-go/internal/logging"
)

// RequestIDHeader carries the request id in both directions.
const RequestIDHeader = "X-Request-ID"

var validRequestID = regexp.MustCompile(`^[A-Za-z0-9._-]{1,64}$`)

func requestIDFrom(r *http.Request) string {
	if incoming := r.Header.Get(RequestIDHeader); validRequestID.MatchString(incoming) {
		return incoming
	}
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// statusRecorder remembers the status code and whether the response has started.
type statusRecorder struct {
	http.ResponseWriter
	status  int
	started bool
}

func (w *statusRecorder) WriteHeader(code int) {
	if !w.started {
		w.status = code
		w.started = true
	}
	w.ResponseWriter.WriteHeader(code)
}

func (w *statusRecorder) Write(b []byte) (int, error) {
	if !w.started {
		w.WriteHeader(http.StatusOK)
	}
	return w.ResponseWriter.Write(b)
}

func (w *statusRecorder) Unwrap() http.ResponseWriter { return w.ResponseWriter }

// requestContext assigns the request id, sets X-Request-ID and nosniff on every response, writes
// the access log (method, path, status, duration: never the query string) and turns a panic
// into the generic 500 envelope.
func requestContext(next http.Handler, accessLog, errorLog *slog.Logger) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requestID := requestIDFrom(r)
		ctx := logging.WithRequestID(r.Context(), requestID)
		r = r.WithContext(ctx)

		h := w.Header()
		h.Set(RequestIDHeader, requestID)
		if h.Get("X-Content-Type-Options") == "" {
			h.Set("X-Content-Type-Options", "nosniff")
		}

		rec := &statusRecorder{ResponseWriter: w, status: http.StatusInternalServerError}
		started := time.Now()
		defer func() {
			if p := recover(); p != nil {
				if p == http.ErrAbortHandler {
					panic(p)
				}
				// Panic type and stack only; never the panic value or request data.
				errorLog.ErrorContext(ctx, "unhandled error",
					"panic_type", fmt.Sprintf("%T", p), "stack", string(debug.Stack()))
				if !rec.started {
					apierr.Write(rec, apierr.Internal(), requestID)
				} else {
					rec.status = http.StatusInternalServerError
				}
			}
			accessLog.InfoContext(ctx, fmt.Sprintf("%s %s %d %.1fms",
				r.Method, r.URL.Path, rec.status, float64(time.Since(started).Microseconds())/1000))
		}()
		next.ServeHTTP(rec, r)
		if !rec.started {
			rec.status = http.StatusOK
		}
	})
}
