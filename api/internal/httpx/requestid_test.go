package httpx

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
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

func isUUIDv7(t *testing.T, id string) bool {
	t.Helper()

	if len(id) != 36 {
		t.Errorf("expected 36 character ID, got %d: %q", len(id), id)
		return false
	}

	for i := 0; i < len(id); i++ {
		if i == 8 || i == 13 || i == 18 || i == 23 {
			if id[i] != '-' {
				t.Errorf("expected hyphen at %d, got %q", i, id)
				return false
			}

			continue
		}

		c := id[i]

		if (c < '0' || c > '9') && (c < 'a' || c > 'f') {
			t.Errorf("expected lowercase hex at %d, got %q", i, c)
			return false
		}
	}

	if id[14] != '7' {
		t.Errorf("expected version 7, got %q", id[14])
		return false
	}

	if v := id[19]; v != '8' && v != '9' && v != 'a' && v != 'b' {
		t.Errorf("expected RFC 4122 variant, got %q", v)
		return false
	}

	return true
}

func TestRequestID_GeneratesUUIDv7(t *testing.T) {
	rec, contextID := serve(t, "")

	if got := rec.Header().Get(HeaderRequestID); got == "" {
		t.Fatal("expected X-Request-ID response header")
	}

	if !isUUIDv7(t, rec.Header().Get(HeaderRequestID)) {
		t.Fatalf("expected UUIDv7 response header, got %q", rec.Header().Get(HeaderRequestID))
	}

	if contextID == "" {
		t.Fatal("expected request ID in context")
	}
}

func TestRequestID_ContextMatchesHeader(t *testing.T) {
	rec, contextID := serve(t, "")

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
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec, contextID := serve(t, tt.incoming)

			got := rec.Header().Get(HeaderRequestID)

			if got == tt.incoming {
				t.Errorf("expected incoming ID %q to be replaced", tt.incoming)
			}

			if !isUUIDv7(t, got) {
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
