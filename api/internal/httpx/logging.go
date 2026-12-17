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

// requestLog is shared by pointer through the request context: auth middleware
// enriches it after r.WithContext, when derived values cannot reach the outer
// Logging middleware. Access is single-goroutine; the mutex is defensive.
type requestLog struct {
	mu        sync.Mutex
	userID    int
	hasUserID bool
	keyID     int
	hasKeyID  bool
	errMsg    string
	hasError  bool
}

type requestLogSnapshot struct {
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

func (l *requestLog) snapshot() requestLogSnapshot {
	l.mu.Lock()
	defer l.mu.Unlock()

	return requestLogSnapshot{
		userID:    l.userID,
		hasUserID: l.hasUserID,
		keyID:     l.keyID,
		hasKeyID:  l.hasKeyID,
		errMsg:    l.errMsg,
		hasError:  l.hasError,
	}
}

func requestLogFromContext(ctx context.Context) *requestLog {
	rec, _ := ctx.Value(keyLogRecord).(*requestLog)

	return rec
}

// RecordRequestUserID records the application user ID when request logging is active.
func RecordRequestUserID(ctx context.Context, id int) {
	if rec := requestLogFromContext(ctx); rec != nil {
		rec.setUserID(id)
	}
}

// RecordRequestKeyID records the API key ID when request logging is active.
func RecordRequestKeyID(ctx context.Context, id int) {
	if rec := requestLogFromContext(ctx); rec != nil {
		rec.setKeyID(id)
	}
}

// RecordRequestError records an error when request logging is active.
func RecordRequestError(ctx context.Context, err error) {
	if rec := requestLogFromContext(ctx); rec != nil {
		rec.setError(err)
	}
}

// NewLoggerFromEnv builds a JSON logger at LOG_LEVEL, defaulting to info on invalid values.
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

// Logging emits one JSON line per request; mount it after RequestID and before auth.
func Logging(logger *slog.Logger) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			start := time.Now()

			rec := &requestLog{}
			ctx := context.WithValue(r.Context(), keyLogRecord, rec)
			requestID, _ := RequestIDFromContext(ctx)
			sw := &statusRecorder{ResponseWriter: w, status: http.StatusOK}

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

// statusRecorder tracks the final status while forwarding Flush, Hijack, and Unwrap.
type statusRecorder struct {
	http.ResponseWriter
	status      int
	wroteHeader bool
}

func (w *statusRecorder) WriteHeader(status int) {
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

func (w *statusRecorder) Write(b []byte) (int, error) {
	if !w.wroteHeader {
		w.wroteHeader = true
		w.status = http.StatusOK
	}

	return w.ResponseWriter.Write(b)
}

func (w *statusRecorder) Flush() {
	if !w.wroteHeader {
		w.WriteHeader(http.StatusOK)
	}

	if flusher, ok := w.ResponseWriter.(http.Flusher); ok {
		flusher.Flush()
	}
}

func (w *statusRecorder) Hijack() (net.Conn, *bufio.ReadWriter, error) {
	if hijacker, ok := w.ResponseWriter.(http.Hijacker); ok {
		return hijacker.Hijack()
	}

	return nil, nil, http.ErrNotSupported
}

func (w *statusRecorder) Unwrap() http.ResponseWriter {
	return w.ResponseWriter
}
