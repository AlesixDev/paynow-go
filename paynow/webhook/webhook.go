// Package webhook verifies and parses PayNow JSON (v1) webhooks.
//
// Most servers only need [NewHandler]. Use [Verifier] directly when the
// request does not arrive through net/http.
package webhook

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"time"
)

const (
	// SignatureHeader carries the base64 HMAC-SHA256 signature.
	SignatureHeader = "PayNow-Signature"
	// TimestampHeader carries the signing time in Unix milliseconds.
	TimestampHeader = "PayNow-Timestamp"

	// DefaultTolerance is the maximum request age recommended by PayNow.
	DefaultTolerance = 5 * time.Minute
)

// Verification and parsing errors.
var (
	ErrInvalidConfig    = errors.New("webhook: invalid configuration")
	ErrMissingHeaders   = errors.New("webhook: missing signature headers")
	ErrInvalidTimestamp = errors.New("webhook: invalid timestamp")
	ErrStaleTimestamp   = errors.New("webhook: timestamp out of tolerance")
	ErrInvalidSignature = errors.New("webhook: invalid signature")
	ErrInvalidPayload   = errors.New("webhook: invalid payload")
)

// EventType identifies what happened.
type EventType string

// Event is a verified webhook notification.
type Event struct {
	Type EventType
	// ID is unique per event. PayNow retries deliveries, so store it and skip
	// the ones already processed.
	ID string
	// Body is a pointer to the payload type of the event, such as
	// *OrderCompletedBody, or UnknownBody for events this version predates.
	Body any
}

// UnknownBody is the raw payload of an event type this package does not know.
type UnknownBody json.RawMessage

// Verifier checks webhook signatures. It is safe for concurrent use.
type Verifier struct {
	// secret is a closure so that printing a Verifier does not reveal it.
	secret    func() []byte
	tolerance time.Duration
	now       func() time.Time
}

// NewVerifier returns a Verifier for a webhook signing secret. A tolerance of
// zero means [DefaultTolerance].
func NewVerifier(secret string, tolerance time.Duration) (*Verifier, error) {
	// An empty key would accept signatures that anyone can compute.
	if secret == "" {
		return nil, fmt.Errorf("%w: missing signing secret", ErrInvalidConfig)
	}

	if tolerance < 0 {
		return nil, fmt.Errorf("%w: negative tolerance", ErrInvalidConfig)
	}

	if tolerance == 0 {
		tolerance = DefaultTolerance
	}

	return &Verifier{
		secret:    func() []byte { return []byte(secret) },
		tolerance: tolerance,
		now:       time.Now,
	}, nil
}

// Verify checks the signature and age of a request. body must be the exact
// bytes received.
func (v *Verifier) Verify(timestamp, signature string, body []byte) error {
	if timestamp == "" || signature == "" {
		return ErrMissingHeaders
	}

	millis, err := strconv.ParseInt(timestamp, 10, 64)

	if err != nil {
		return ErrInvalidTimestamp
	}

	provided, err := base64.StdEncoding.DecodeString(signature)

	if err != nil {
		return ErrInvalidSignature
	}

	if !hmac.Equal(provided, computeMAC(v.secret(), timestamp, body)) {
		return ErrInvalidSignature
	}

	now := v.now()
	signedAt := time.UnixMilli(millis)

	if signedAt.Before(now.Add(-v.tolerance)) || signedAt.After(now.Add(v.tolerance)) {
		return ErrStaleTimestamp
	}

	return nil
}

// Sign returns the header values PayNow would send for body. It is meant for
// testing webhook endpoints.
func Sign(secret string, at time.Time, body []byte) (timestamp, signature string) {
	timestamp = strconv.FormatInt(at.UnixMilli(), 10)

	return timestamp, base64.StdEncoding.EncodeToString(computeMAC([]byte(secret), timestamp, body))
}

func computeMAC(secret []byte, timestamp string, body []byte) []byte {
	mac := hmac.New(sha256.New, secret)
	mac.Write([]byte(timestamp))
	mac.Write([]byte("."))
	mac.Write(body)

	return mac.Sum(nil)
}

// Parse decodes a webhook payload. It does not check its authenticity: call
// [Verifier.Verify] first.
func Parse(payload []byte) (*Event, error) {
	var envelope struct {
		Type EventType       `json:"event_type"`
		ID   string          `json:"event_id"`
		Body json.RawMessage `json:"body"`
	}

	if err := json.Unmarshal(payload, &envelope); err != nil {
		return nil, fmt.Errorf("%w: %w", ErrInvalidPayload, err)
	}

	if envelope.Type == "" || envelope.ID == "" {
		return nil, fmt.Errorf("%w: missing event type or ID", ErrInvalidPayload)
	}

	event := &Event{Type: envelope.Type, ID: envelope.ID}
	body := newBody(envelope.Type)

	if body == nil {
		event.Body = UnknownBody(envelope.Body)
		return event, nil
	}

	if len(envelope.Body) == 0 || string(envelope.Body) == "null" {
		return nil, fmt.Errorf("%w: %s without body", ErrInvalidPayload, envelope.Type)
	}

	if err := json.Unmarshal(envelope.Body, body); err != nil {
		return nil, fmt.Errorf("%w: %s: %w", ErrInvalidPayload, envelope.Type, err)
	}

	event.Body = body

	return event, nil
}
