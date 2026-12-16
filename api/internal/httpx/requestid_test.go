package httpx

import (
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// serve runs a request through the middleware with a handler that records the
// context ID and returns a 200.
func serve(t *testing.T, incoming string) (*httptest.ResponseRecorder, string) {
	t.Helper()

	var contextID string

	handler := RequestID()(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id, ok := RequestIDFromContext(r.Context())

		if !ok {
			t.Error("expected request ID in context")
		}

		contextID = id

		w.WriteHeader(http.StatusOK)
	}))

	req := httptest.NewRequest(http.MethodGet, "/healthz", nil)

	if incoming != "" {
		req.Header.Set(HeaderRequestID, incoming)
	}

	rec := httptest.NewRecorder()

	handler.ServeHTTP(rec, req)

	return rec, contextID
}

func isUUIDv7(id string) bool {
	if len(id) != 36 {
		return false
	}

	for i := 0; i < len(id); i++ {
		if i == 8 || i == 13 || i == 18 || i == 23 {
			if id[i] != '-' {
				return false
			}

			continue
		}

		c := id[i]

		if (c < '0' || c > '9') && (c < 'a' || c > 'f') {
			return false
		}
	}

	return id[14] == '7' && (id[19] == '8' || id[19] == '9' || id[19] == 'a' || id[19] == 'b')
}

// uuidv7Millis decodes the 48-bit big-endian millisecond timestamp that UUIDv7
// stores in bytes 0-5.
func uuidv7Millis(t *testing.T, id string) uint64 {
	t.Helper()

	raw, err := hex.DecodeString(id[0:8] + id[9:13])

	if err != nil {
		t.Fatalf("decoding timestamp of %q: %v", id, err)
	}

	var ms uint64

	for _, b := range raw {
		ms = ms<<8 | uint64(b)
	}

	return ms
}

func TestRequestID_GeneratesUUIDv7(t *testing.T) {
	rec, contextID := serve(t, "")

	got := rec.Header().Get(HeaderRequestID)

	if got == "" {
		t.Fatal("expected X-Request-ID response header")
	}

	if !isUUIDv7(got) {
		t.Fatalf("expected UUIDv7 response header, got %q", got)
	}

	if contextID == "" {
		t.Fatal("expected request ID in context")
	}
}

func TestRequestID_GenerationTimestampIsCurrent(t *testing.T) {
	rec, _ := serve(t, "")

	id := rec.Header().Get(HeaderRequestID)

	if !isUUIDv7(id) {
		t.Fatalf("expected UUIDv7 response header, got %q", id)
	}

	before := time.Now().UnixMilli()
	ms := uuidv7Millis(t, id)
	after := time.Now().UnixMilli()

	if ms+1000 < uint64(before) || ms > uint64(after)+1000 {
		t.Errorf("expected timestamp within one second of %d, got %d", before, ms)
	}
}

func TestRequestID_ContextMatchesHeader(t *testing.T) {
	rec, contextID := serve(t, "")

	if contextID == "" {
		t.Fatal("expected request ID in context")
	}

	if got := rec.Header().Get(HeaderRequestID); contextID != got {
		t.Errorf("expected context ID %q to match header %q", contextID, got)
	}
}

func TestRequestID_PropagatesIncoming(t *testing.T) {
	tests := []struct {
		name     string
		incoming string
		want     string
	}{
		{name: "uuid", incoming: "0192f3a4-1111-7000-8000-000000000000", want: "0192f3a4-1111-7000-8000-000000000000"},
		{name: "opaque token", incoming: "edge-proxy-abc123", want: "edge-proxy-abc123"},
		{name: "trimmed", incoming: "  spaced-id  ", want: "spaced-id"},
		{name: "max length", incoming: strings.Repeat("a", maxRequestIDLen), want: strings.Repeat("a", maxRequestIDLen)},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec, contextID := serve(t, tt.incoming)

			if got := rec.Header().Get(HeaderRequestID); got != tt.want {
				t.Errorf("expected header %q, got %q", tt.want, got)
			}

			if contextID != tt.want {
				t.Errorf("expected context ID %q, got %q", tt.want, contextID)
			}
		})
	}
}

func TestRequestID_RegeneratesUnsafeIncoming(t *testing.T) {
	tests := []struct {
		name     string
		incoming string
	}{
		{name: "too long", incoming: strings.Repeat("a", maxRequestIDLen+1)},
		{name: "control character", incoming: "abc\n123"},
		{name: "non ascii", incoming: "abc\u00e9123"},
		{name: "whitespace only", incoming: "   "},
		{name: "interior space", incoming: "a b"},
		{name: "tab", incoming: "a\tb"},
		{name: "del", incoming: "\x7f"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec, contextID := serve(t, tt.incoming)

			got := rec.Header().Get(HeaderRequestID)

			if got == tt.incoming {
				t.Errorf("expected incoming ID %q to be replaced", tt.incoming)
			}

			if !isUUIDv7(got) {
				t.Errorf("expected generated UUIDv7, got %q", got)
			}

			if contextID != got {
				t.Errorf("expected context ID %q to match header %q", contextID, got)
			}
		})
	}
}

func TestRequestID_UniquePerRequest(t *testing.T) {
	seen := make(map[string]bool)

	for i := 0; i < 100; i++ {
		rec, _ := serve(t, "")

		id := rec.Header().Get(HeaderRequestID)

		if seen[id] {
			t.Fatalf("duplicate request ID generated: %q", id)
		}

		seen[id] = true
	}
}

func TestRequestIDFromContext_Missing(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/healthz", nil)

	if id, ok := RequestIDFromContext(req.Context()); ok {
		t.Errorf("expected no request ID, got %q", id)
	}
}
