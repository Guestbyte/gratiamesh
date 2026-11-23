package webhooks

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"
)

const (
	HeaderSignature      = "X-Gratia-Signature"
	HeaderTimestamp      = "X-Gratia-Timestamp"
	HeaderIdempotencyKey = "X-Gratia-Idempotency-Key"

	signaturePrefix = "sha256="
	DefaultSkew     = 300 * time.Second
)

// Sign returns the Gratia signature header value for body + unix timestamp.
func Sign(body []byte, secret string, ts int64) string {
	mac := hmac.New(sha256.New, []byte(secret))
	_, _ = mac.Write(body)
	sum := mac.Sum(nil)
	_ = ts // timestamp is validated separately; signature is over raw body only (D10 / §4.3).
	return signaturePrefix + hex.EncodeToString(sum)
}

// SignWithTimestamp includes the timestamp in the MAC payload as "ts.body".
// V1 canonical (§4.3): HMAC of raw body only. Prefer Sign for emitters.
func SignBody(body []byte, secret string) string {
	return Sign(body, secret, 0)
}

// VerifyResult is the outcome of header + body verification.
type VerifyResult struct {
	Timestamp int64
	OK        bool
	Reason    string
}

// Verify checks X-Gratia-Signature and X-Gratia-Timestamp against the raw body.
// secret must be the plaintext webhook secret (decrypt from secret_enc first).
func Verify(headers http.Header, body []byte, secret string, now time.Time, skew time.Duration) VerifyResult {
	if skew <= 0 {
		skew = DefaultSkew
	}
	sig := strings.TrimSpace(headers.Get(HeaderSignature))
	tsRaw := strings.TrimSpace(headers.Get(HeaderTimestamp))
	if sig == "" || tsRaw == "" {
		return VerifyResult{OK: false, Reason: "missing signature or timestamp"}
	}
	ts, err := strconv.ParseInt(tsRaw, 10, 64)
	if err != nil {
		return VerifyResult{OK: false, Reason: "invalid timestamp"}
	}
	delta := now.Unix() - ts
	if delta < 0 {
		delta = -delta
	}
	if time.Duration(delta)*time.Second > skew {
		return VerifyResult{Timestamp: ts, OK: false, Reason: "timestamp outside allowed window"}
	}
	if !strings.HasPrefix(sig, signaturePrefix) {
		return VerifyResult{Timestamp: ts, OK: false, Reason: "invalid signature format"}
	}
	want := SignBody(body, secret)
	if !hmac.Equal([]byte(sig), []byte(want)) {
		return VerifyResult{Timestamp: ts, OK: false, Reason: "signature mismatch"}
	}
	return VerifyResult{Timestamp: ts, OK: true}
}

// IdempotencyKeyFrom returns the caller key or a deterministic fallback.
func IdempotencyKeyFrom(headers http.Header, body []byte, ts int64) string {
	if k := strings.TrimSpace(headers.Get(HeaderIdempotencyKey)); k != "" {
		return k
	}
	h := sha256.New()
	_, _ = fmt.Fprintf(h, "%d.", ts)
	_, _ = h.Write(body)
	return hex.EncodeToString(h.Sum(nil))
}
