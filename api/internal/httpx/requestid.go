// Package httpx holds cross-cutting HTTP middleware shared by every route.
package httpx

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"net/http"
	"strings"
	"time"
)

// HeaderRequestID is the request and response header carrying the correlation
// ID.
const HeaderRequestID = "X-Request-ID"

// maxRequestIDLen bounds an incoming X-Request-ID so a client cannot push
// unbounded or unsafe values into logs and response headers.
const maxRequestIDLen = 128

type contextKey string

const keyRequestID contextKey = "request_id"

// RequestIDFromContext returns the request ID assigned by RequestID. It is the
// accessor downstream handlers and loggers use for correlation.
func RequestIDFromContext(ctx context.Context) (string, bool) {
	id, ok := ctx.Value(keyRequestID).(string)

	if !ok || id == "" {
		return "", false
	}

	return id, true
}

// RequestID returns middleware that assigns every request a correlation ID,
// reusing an incoming X-Request-ID when it is safe to do so. The ID is exposed
// on the response header and via RequestIDFromContext. Mount it first, so
// unauthenticated paths such as /healthz are covered too.
//
// chi's middleware.RequestID is deliberately not used: it emits a different ID
// format, ignores the incoming header and sets no response header, so stacking
// both would produce two unrelated IDs per request.
func RequestID() func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			id := incomingRequestID(r)

			if id == "" {
				id = newRequestID()
			}

			w.Header().Set(HeaderRequestID, id)

			next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), keyRequestID, id)))
		})
	}
}

// incomingRequestID returns the trimmed X-Request-ID when it is visible ASCII
// (0x21-0x7e) of a bounded length, and "" otherwise so a fresh ID is generated.
func incomingRequestID(r *http.Request) string {
	id := strings.TrimSpace(r.Header.Get(HeaderRequestID))

	if id == "" || len(id) > maxRequestIDLen {
		return ""
	}

	for i := 0; i < len(id); i++ {
		if id[i] < 0x21 || id[i] > 0x7e {
			return ""
		}
	}

	return id
}

// newRequestID returns a UUIDv7: a 48-bit millisecond timestamp followed by
// random bits, so IDs sort by creation time. crypto/rand.Read never fails.
func newRequestID() string {
	var id [16]byte

	ms := uint64(time.Now().UnixMilli())

	id[0] = byte(ms >> 40)
	id[1] = byte(ms >> 32)
	id[2] = byte(ms >> 24)
	id[3] = byte(ms >> 16)
	id[4] = byte(ms >> 8)
	id[5] = byte(ms)

	_, _ = rand.Read(id[6:])

	id[6] = 0x70 | id[6]&0x0f // version 7
	id[8] = 0x80 | id[8]&0x3f // RFC 4122 variant

	return formatUUID(id)
}

func formatUUID(id [16]byte) string {
	var buf [36]byte

	hex.Encode(buf[0:8], id[0:4])
	buf[8] = '-'
	hex.Encode(buf[9:13], id[4:6])
	buf[13] = '-'
	hex.Encode(buf[14:18], id[6:8])
	buf[18] = '-'
	hex.Encode(buf[19:23], id[8:10])
	buf[23] = '-'
	hex.Encode(buf[24:36], id[10:16])

	return string(buf[:])
}
