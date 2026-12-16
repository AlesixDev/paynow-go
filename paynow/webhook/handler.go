package webhook

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"time"
)

// DefaultMaxBodyBytes is the largest payload a handler reads by default.
const DefaultMaxBodyBytes = 1 << 20

// HandlerFunc processes a verified event. Returning an error answers with a
// 500, which makes PayNow retry the delivery later.
type HandlerFunc func(ctx context.Context, event *Event) error

// Option configures a handler.
type Option func(*handler)

type handler struct {
	verifier  *Verifier
	process   HandlerFunc
	onError   func(*http.Request, error)
	tolerance time.Duration
	maxBytes  int64
}

// WithTolerance changes the maximum difference between the signing time and
// the local clock. The default is [DefaultTolerance].
func WithTolerance(tolerance time.Duration) Option {
	return func(h *handler) { h.tolerance = tolerance }
}

// WithMaxBodyBytes changes the largest payload accepted.
func WithMaxBodyBytes(n int64) Option {
	return func(h *handler) { h.maxBytes = n }
}

// WithErrorHook registers a function called with every rejected request and
// every error returned by the HandlerFunc, typically for logging. Responses
// never include these details.
func WithErrorHook(hook func(*http.Request, error)) Option {
	return func(h *handler) { h.onError = hook }
}

// NewHandler returns an http.Handler that verifies, parses and dispatches
// webhooks. Requests that fail verification never reach process.
func NewHandler(secret string, process HandlerFunc, opts ...Option) (http.Handler, error) {
	if process == nil {
		return nil, fmt.Errorf("%w: nil HandlerFunc", ErrInvalidConfig)
	}

	h := &handler{
		process:  process,
		onError:  func(*http.Request, error) {},
		maxBytes: DefaultMaxBodyBytes,
	}

	for _, opt := range opts {
		opt(h)
	}

	if h.onError == nil || h.maxBytes <= 0 {
		return nil, fmt.Errorf("%w: invalid handler option", ErrInvalidConfig)
	}

	verifier, err := NewVerifier(secret, h.tolerance)

	if err != nil {
		return nil, err
	}

	h.verifier = verifier

	return h, nil
}

// ServeHTTP implements http.Handler.
func (h *handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", http.MethodPost)
		respondError(w, http.StatusMethodNotAllowed)
		return
	}

	event, err := h.receive(w, r)

	if err != nil {
		h.onError(r, err)
		respondError(w, rejectionStatus(err))
		return
	}

	if err := h.process(r.Context(), event); err != nil {
		h.onError(r, fmt.Errorf("webhook: process %s %s: %w", event.Type, event.ID, err))
		respondError(w, http.StatusInternalServerError)
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

func (h *handler) receive(w http.ResponseWriter, r *http.Request) (*Event, error) {
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, h.maxBytes))

	if err != nil {
		return nil, fmt.Errorf("webhook: read body: %w", err)
	}

	if err := h.verifier.Verify(r.Header.Get(TimestampHeader), r.Header.Get(SignatureHeader), body); err != nil {
		return nil, err
	}

	return Parse(body)
}

func rejectionStatus(err error) int {
	var tooLarge *http.MaxBytesError

	if errors.As(err, &tooLarge) {
		return http.StatusRequestEntityTooLarge
	}

	if errors.Is(err, ErrInvalidSignature) || errors.Is(err, ErrStaleTimestamp) {
		return http.StatusUnauthorized
	}

	return http.StatusBadRequest
}

func respondError(w http.ResponseWriter, status int) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(map[string]string{"error": http.StatusText(status)})
}
