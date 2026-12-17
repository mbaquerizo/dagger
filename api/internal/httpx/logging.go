package httpx

import (
	"bufio"
	"context"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"
)

const keyLogRecord contextKey = "log_record"

// requestLog holds per-request fields that middleware downstream of Logging
// enriches after the request context has been derived. It is stored by pointer
// in the context because auth middleware chains r.WithContext: derived contexts
// do not propagate values back up to the outer logging middleware, but they do
// retain the pointer, so writes made here are visible after ServeHTTP returns.
// Access is single-goroutine per request; the mutex is defensive.
type requestLog struct {
	mu        sync.Mutex
	userID    int
	hasUserID bool
	keyID     int
	hasKeyID  bool
	errMsg    string
	hasError  bool
}

type logSnapshot struct {
	userID    int
	hasUserID bool
	keyID     int
	hasKeyID  bool
	errMsg    string
	hasError  bool
}

func (l *requestLog) setUserID(id int) {
	l.mu.Lock()
	l.userID = id
	l.hasUserID = true
	l.mu.Unlock()
}

func (l *requestLog) setKeyID(id int) {
	l.mu.Lock()
	l.keyID = id
	l.hasKeyID = true
	l.mu.Unlock()
}

func (l *requestLog) setError(err error) {
	if err == nil {
		return
	}

	l.mu.Lock()
	l.errMsg = err.Error()
	l.hasError = true
	l.mu.Unlock()
}

func (l *requestLog) snapshot() logSnapshot {
	l.mu.Lock()
	defer l.mu.Unlock()

	return logSnapshot{
		userID:    l.userID,
		hasUserID: l.hasUserID,
		keyID:     l.keyID,
		hasKeyID:  l.hasKeyID,
		errMsg:    l.errMsg,
		hasError:  l.hasError,
	}
}

func logRecordFromContext(ctx context.Context) *requestLog {
	rec, _ := ctx.Value(keyLogRecord).(*requestLog)

	return rec
}

// SetLogUserID records the authenticated application user ID for the request's
// log line. It is a no-op when Logging middleware is not installed.
func SetLogUserID(ctx context.Context, id int) {
	if rec := logRecordFromContext(ctx); rec != nil {
		rec.setUserID(id)
	}
}

// SetLogKeyID records the authenticated API key ID for the request's log line.
// It is a no-op when Logging middleware is not installed.
func SetLogKeyID(ctx context.Context, id int) {
	if rec := logRecordFromContext(ctx); rec != nil {
		rec.setKeyID(id)
	}
}

// SetLogError records an error message for a 5xx log line. It is a no-op when
// Logging middleware is not installed or err is nil.
func SetLogError(ctx context.Context, err error) {
	if rec := logRecordFromContext(ctx); rec != nil {
		rec.setError(err)
	}
}

// NewLoggerFromEnv builds the service's structured JSON logger. LOG_LEVEL
// accepts debug, info, warn (or warning), and error, case-insensitively; unset
// or invalid values fall back to info.
func NewLoggerFromEnv() *slog.Logger {
	return slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{
		Level: parseLogLevel(os.Getenv("LOG_LEVEL")),
	}))
}

func parseLogLevel(raw string) slog.Level {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "debug":
		return slog.LevelDebug
	case "warn", "warning":
		return slog.LevelWarn
	case "error":
		return slog.LevelError
	default:
		return slog.LevelInfo
	}
}

// Logging returns middleware that emits one JSON log line per request, after
// the response is written. Mount it immediately after RequestID and before both
// auth stacks so /healthz and rejected requests are covered too. Auth middleware
// enriches the shared per-request record with SetLogUserID and SetLogKeyID;
// 5xx responses log at error and include error only when SetLogError recorded
// one.
func Logging(logger *slog.Logger) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			start := time.Now()

			rec := &requestLog{}
			ctx := context.WithValue(r.Context(), keyLogRecord, rec)
			requestID, _ := RequestIDFromContext(ctx)
			sw := &statusWriter{ResponseWriter: w, status: http.StatusOK}

			defer func() {
				p := recover()

				if p != nil {
					if !rec.snapshot().hasError {
						rec.setError(fmt.Errorf("panic: %v", p))
					}

					if !sw.wroteHeader {
						sw.status = http.StatusInternalServerError
					}
				}

				fields := rec.snapshot()

				level := slog.LevelInfo

				if sw.status >= http.StatusInternalServerError || p != nil {
					level = slog.LevelError
				}

				attrs := make([]slog.Attr, 0, 8)
				attrs = append(attrs,
					slog.String("request_id", requestID),
					slog.String("method", r.Method),
					slog.String("path", r.URL.Path),
					slog.Int("status", sw.status),
					slog.Int64("latency_ms", time.Since(start).Milliseconds()),
				)

				if fields.hasUserID {
					attrs = append(attrs, slog.Int("user_id", fields.userID))
				}

				if fields.hasKeyID {
					attrs = append(attrs, slog.Int("key_id", fields.keyID))
				}

				if fields.hasError {
					attrs = append(attrs, slog.String("error", fields.errMsg))
				}

				logger.LogAttrs(r.Context(), level, "http request", attrs...)

				if p != nil {
					panic(p)
				}
			}()

			next.ServeHTTP(sw, r.WithContext(ctx))
		})
	}
}

// statusWriter records the response status while preserving streaming and
// hijacking through http.Flusher, http.Hijacker, and Unwrap for
// http.ResponseController.
type statusWriter struct {
	http.ResponseWriter
	status      int
	wroteHeader bool
}

func (w *statusWriter) WriteHeader(status int) {
	if w.wroteHeader {
		return
	}

	if status < 200 {
		w.ResponseWriter.WriteHeader(status)
		return
	}

	w.wroteHeader = true
	w.status = status
	w.ResponseWriter.WriteHeader(status)
}

func (w *statusWriter) Write(b []byte) (int, error) {
	if !w.wroteHeader {
		w.wroteHeader = true
		w.status = http.StatusOK
	}

	return w.ResponseWriter.Write(b)
}

func (w *statusWriter) Flush() {
	if !w.wroteHeader {
		w.WriteHeader(http.StatusOK)
	}

	if flusher, ok := w.ResponseWriter.(http.Flusher); ok {
		flusher.Flush()
	}
}

func (w *statusWriter) Hijack() (net.Conn, *bufio.ReadWriter, error) {
	if hijacker, ok := w.ResponseWriter.(http.Hijacker); ok {
		return hijacker.Hijack()
	}

	return nil, nil, http.ErrNotSupported
}

func (w *statusWriter) Unwrap() http.ResponseWriter {
	return w.ResponseWriter
}
