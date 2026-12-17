package httpx

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func newTestLogger(buf *bytes.Buffer) *slog.Logger {
	return slog.New(slog.NewJSONHandler(buf, &slog.HandlerOptions{Level: slog.LevelDebug}))
}

func decodeLogLine(t *testing.T, buf *bytes.Buffer) map[string]any {
	t.Helper()

	out := strings.TrimSpace(buf.String())

	if out == "" {
		t.Fatal("expected a log line")
	}

	if strings.Contains(out, "\n") {
		t.Errorf("expected a single JSON log line, got %q", out)
	}

	var entry map[string]any

	if err := json.Unmarshal([]byte(out), &entry); err != nil {
		t.Fatalf("decoding log line: %v (line %q)", err, out)
	}

	return entry
}

func TestLogging_LogsJSONFields(t *testing.T) {
	var buf bytes.Buffer

	logger := newTestLogger(&buf)

	handler := RequestID()(Logging(logger)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		RecordRequestUserID(r.Context(), 42)
		RecordRequestKeyID(r.Context(), 7)

		w.WriteHeader(http.StatusCreated)
		w.Write([]byte(`{"ok":true}`))
	})))

	req := httptest.NewRequest(http.MethodPost, "/api/v1/things?token=query-secret", nil)
	req.Header.Set("Authorization", "Bearer header-secret")

	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	entry := decodeLogLine(t, &buf)

	if entry["level"] != "INFO" {
		t.Errorf("expected INFO level, got %v", entry["level"])
	}

	if entry["msg"] != "http request" {
		t.Errorf("expected http request message, got %v", entry["msg"])
	}

	if got := entry["request_id"]; got != rec.Header().Get(HeaderRequestID) || got == "" {
		t.Errorf("expected request_id to match response header, got %v", got)
	}

	if entry["method"] != http.MethodPost {
		t.Errorf("expected POST method, got %v", entry["method"])
	}

	if entry["path"] != "/api/v1/things" {
		t.Errorf("expected path without query, got %v", entry["path"])
	}

	if entry["status"] != float64(http.StatusCreated) {
		t.Errorf("expected status 201, got %v", entry["status"])
	}

	if latency, ok := entry["latency_ms"].(float64); !ok || latency < 0 {
		t.Errorf("expected non-negative numeric latency_ms, got %v", entry["latency_ms"])
	}

	if entry["user_id"] != float64(42) {
		t.Errorf("expected user_id 42, got %v", entry["user_id"])
	}

	if entry["key_id"] != float64(7) {
		t.Errorf("expected key_id 7, got %v", entry["key_id"])
	}

	if strings.Contains(buf.String(), "secret") {
		t.Errorf("log leaked request secret: %s", buf.String())
	}
}

func TestLogging_OmitsUnknownFieldsAndDefaultsStatusTo200(t *testing.T) {
	var buf bytes.Buffer

	logger := newTestLogger(&buf)
	handler := RequestID()(Logging(logger)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte("ok"))
	})))

	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/healthz", nil))

	entry := decodeLogLine(t, &buf)

	if entry["status"] != float64(http.StatusOK) {
		t.Errorf("expected status 200, got %v", entry["status"])
	}

	for _, key := range []string{"user_id", "key_id", "error"} {
		if _, ok := entry[key]; ok {
			t.Errorf("expected %s to be omitted, got %v", key, entry[key])
		}
	}
}

func TestLogging_Records204Status(t *testing.T) {
	var buf bytes.Buffer

	logger := newTestLogger(&buf)
	handler := RequestID()(Logging(logger)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})))

	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodDelete, "/api/v1/things/1", nil))

	if rec.Code != http.StatusNoContent {
		t.Errorf("expected response status 204, got %d", rec.Code)
	}

	entry := decodeLogLine(t, &buf)

	if entry["status"] != float64(http.StatusNoContent) {
		t.Errorf("expected logged status 204, got %v", entry["status"])
	}

	if entry["level"] != "INFO" {
		t.Errorf("expected INFO level, got %v", entry["level"])
	}
}

func TestLogging_Implicit200WithNoWrite(t *testing.T) {
	var buf bytes.Buffer

	logger := newTestLogger(&buf)
	handler := RequestID()(Logging(logger)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
	})))

	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/empty", nil))

	if rec.Code != http.StatusOK {
		t.Errorf("expected response status 200, got %d", rec.Code)
	}

	entry := decodeLogLine(t, &buf)

	if entry["status"] != float64(http.StatusOK) {
		t.Errorf("expected logged status 200, got %v", entry["status"])
	}
}

func TestLogging_PanicStillLogsLine(t *testing.T) {
	var buf bytes.Buffer

	logger := newTestLogger(&buf)
	handler := RequestID()(Logging(logger)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		panic("boom")
	})))

	func() {
		defer func() {
			if got := recover(); got != "boom" {
				t.Fatalf("expected panic to propagate, got %v", got)
			}
		}()

		handler.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/panic", nil))
	}()

	entry := decodeLogLine(t, &buf)

	if entry["level"] != "ERROR" {
		t.Errorf("expected ERROR level, got %v", entry["level"])
	}

	if entry["status"] != float64(http.StatusInternalServerError) {
		t.Errorf("expected status 500, got %v", entry["status"])
	}

	if errMsg, _ := entry["error"].(string); !strings.Contains(errMsg, "boom") {
		t.Errorf("expected panic error, got %v", entry["error"])
	}
}

type recordingResponseWriter struct {
	header http.Header
	codes  []int
	body   bytes.Buffer
}

func newRecordingResponseWriter() *recordingResponseWriter {
	return &recordingResponseWriter{header: make(http.Header)}
}

func (w *recordingResponseWriter) Header() http.Header {
	return w.header
}

func (w *recordingResponseWriter) WriteHeader(status int) {
	w.codes = append(w.codes, status)
}

func (w *recordingResponseWriter) Write(b []byte) (int, error) {
	return w.body.Write(b)
}

func TestLogging_EarlyHintsDoesNotLatchStatus(t *testing.T) {
	var buf bytes.Buffer

	logger := newTestLogger(&buf)
	handler := RequestID()(Logging(logger)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusEarlyHints)
		w.WriteHeader(http.StatusCreated)
	})))

	rec := newRecordingResponseWriter()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/resource", nil))

	if len(rec.codes) != 2 || rec.codes[0] != http.StatusEarlyHints || rec.codes[1] != http.StatusCreated {
		t.Errorf("expected underlying 103 then 201, got %v", rec.codes)
	}

	entry := decodeLogLine(t, &buf)

	if entry["status"] != float64(http.StatusCreated) {
		t.Errorf("expected final logged status 201, got %v", entry["status"])
	}
}

func TestLogging_5xxLogsAtErrorWithRecordedError(t *testing.T) {
	var buf bytes.Buffer

	logger := newTestLogger(&buf)
	handler := RequestID()(Logging(logger)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		RecordRequestError(r.Context(), errors.New("database unavailable"))
		http.Error(w, "Internal Server Error", http.StatusInternalServerError)
	})))

	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/issues", nil))

	entry := decodeLogLine(t, &buf)

	if entry["level"] != "ERROR" {
		t.Errorf("expected ERROR level, got %v", entry["level"])
	}

	if entry["status"] != float64(http.StatusInternalServerError) {
		t.Errorf("expected status 500, got %v", entry["status"])
	}

	if entry["error"] != "database unavailable" {
		t.Errorf("expected recorded error, got %v", entry["error"])
	}
}

func TestLogging_5xxWithoutRecordedErrorOmitsErrorField(t *testing.T) {
	var buf bytes.Buffer

	logger := newTestLogger(&buf)
	handler := RequestID()(Logging(logger)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadGateway)
	})))

	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/issues", nil))

	entry := decodeLogLine(t, &buf)

	if entry["level"] != "ERROR" {
		t.Errorf("expected ERROR level, got %v", entry["level"])
	}

	if _, ok := entry["error"]; ok {
		t.Errorf("expected no error field, got %v", entry["error"])
	}
}

func TestLogging_PreservesFlusher(t *testing.T) {
	var buf bytes.Buffer

	logger := newTestLogger(&buf)
	handler := RequestID()(Logging(logger)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		flusher, ok := w.(http.Flusher)

		if !ok {
			t.Error("expected ResponseWriter to implement http.Flusher")
			return
		}

		flusher.Flush()
		w.Write([]byte("streamed"))
	})))

	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/stream", nil))

	if !rec.Flushed {
		t.Error("expected underlying ResponseWriter to be flushed")
	}

	entry := decodeLogLine(t, &buf)

	if entry["status"] != float64(http.StatusOK) {
		t.Errorf("expected status 200 after flush, got %v", entry["status"])
	}
}

type hijackableResponseWriter struct {
	http.ResponseWriter
	hijacked bool
}

func (w *hijackableResponseWriter) Hijack() (net.Conn, *bufio.ReadWriter, error) {
	w.hijacked = true

	return nil, nil, nil
}

func TestLogging_DelegatesHijacker(t *testing.T) {
	var buf bytes.Buffer

	logger := newTestLogger(&buf)
	handler := RequestID()(Logging(logger)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hijacker, ok := w.(http.Hijacker)

		if !ok {
			t.Error("expected ResponseWriter to implement http.Hijacker")
			return
		}

		if _, _, err := hijacker.Hijack(); err != nil {
			t.Errorf("expected Hijack to delegate, got %v", err)
		}
	})))

	rec := httptest.NewRecorder()
	writer := &hijackableResponseWriter{ResponseWriter: rec}
	handler.ServeHTTP(writer, httptest.NewRequest(http.MethodGet, "/upgrade", nil))

	if !writer.hijacked {
		t.Error("expected underlying Hijack to be called")
	}

	decodeLogLine(t, &buf)
}

func TestLogging_HijackUnsupportedReturnsNotSupported(t *testing.T) {
	var buf bytes.Buffer

	logger := newTestLogger(&buf)
	handler := RequestID()(Logging(logger)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hijacker, ok := w.(http.Hijacker)

		if !ok {
			t.Error("expected ResponseWriter to implement http.Hijacker")
			return
		}

		if _, _, err := hijacker.Hijack(); !errors.Is(err, http.ErrNotSupported) {
			t.Errorf("expected http.ErrNotSupported, got %v", err)
		}
	})))

	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/upgrade", nil))

	decodeLogLine(t, &buf)
}

func TestNewLoggerFromEnv_Levels(t *testing.T) {
	tests := []struct {
		name         string
		value        string
		debugEnabled bool
		infoEnabled  bool
		warnEnabled  bool
		errorEnabled bool
	}{
		{name: "default empty", value: "", infoEnabled: true, warnEnabled: true, errorEnabled: true},
		{name: "info", value: "info", infoEnabled: true, warnEnabled: true, errorEnabled: true},
		{name: "debug", value: "DEBUG", debugEnabled: true, infoEnabled: true, warnEnabled: true, errorEnabled: true},
		{name: "warn", value: "warn", warnEnabled: true, errorEnabled: true},
		{name: "warning alias", value: "Warning", warnEnabled: true, errorEnabled: true},
		{name: "error", value: "error", errorEnabled: true},
		{name: "invalid falls back to info", value: "verbose", infoEnabled: true, warnEnabled: true, errorEnabled: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv("LOG_LEVEL", tt.value)

			logger := NewLoggerFromEnv()

			if _, ok := logger.Handler().(*slog.JSONHandler); !ok {
				t.Fatalf("expected JSON handler, got %T", logger.Handler())
			}

			ctx := context.Background()

			if got := logger.Enabled(ctx, slog.LevelDebug); got != tt.debugEnabled {
				t.Errorf("debug enabled = %v, want %v", got, tt.debugEnabled)
			}

			if got := logger.Enabled(ctx, slog.LevelInfo); got != tt.infoEnabled {
				t.Errorf("info enabled = %v, want %v", got, tt.infoEnabled)
			}

			if got := logger.Enabled(ctx, slog.LevelWarn); got != tt.warnEnabled {
				t.Errorf("warn enabled = %v, want %v", got, tt.warnEnabled)
			}

			if got := logger.Enabled(ctx, slog.LevelError); got != tt.errorEnabled {
				t.Errorf("error enabled = %v, want %v", got, tt.errorEnabled)
			}
		})
	}
}
