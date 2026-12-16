package transport

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// Sentinel errors. API failures match the one for their status code.
var (
	ErrInvalidConfig    = errors.New("paynow: invalid configuration")
	ErrMissingAPIKey    = fmt.Errorf("%w: missing API key", ErrInvalidConfig)
	ErrMissingStoreID   = fmt.Errorf("%w: missing store ID", ErrInvalidConfig)
	ErrMissingToken     = fmt.Errorf("%w: missing game server token", ErrInvalidConfig)
	ErrInvalidRequest   = errors.New("invalid request")
	ErrInvalidResponse  = errors.New("invalid response")
	ErrResponseTooLarge = errors.New("response too large")

	ErrBadRequest   = errors.New("paynow: bad request")
	ErrUnauthorized = errors.New("paynow: unauthorized")
	ErrForbidden    = errors.New("paynow: forbidden")
	ErrNotFound     = errors.New("paynow: not found")
	ErrConflict     = errors.New("paynow: conflict")
	ErrRateLimited  = errors.New("paynow: rate limited")
	ErrServer       = errors.New("paynow: server error")
)

var statusErrors = map[int]error{
	http.StatusBadRequest:          ErrBadRequest,
	http.StatusUnprocessableEntity: ErrBadRequest,
	http.StatusUnauthorized:        ErrUnauthorized,
	http.StatusForbidden:           ErrForbidden,
	http.StatusNotFound:            ErrNotFound,
	http.StatusConflict:            ErrConflict,
	http.StatusTooManyRequests:     ErrRateLimited,
}

// APIError is a non-2xx response from the API.
type APIError struct {
	// StatusCode is the HTTP status of the response.
	StatusCode int
	// Code is the parseable PayNow error code, empty if none was returned.
	Code string
	// Message is the human-readable error message.
	Message string
	// TraceID identifies the request when contacting PayNow support.
	TraceID string
	// Errors lists validation failures. Only some endpoints return it.
	Errors []ValidationError
	// RetryAfter is the delay requested by the server, zero if none.
	RetryAfter time.Duration
	// Method and Path identify the call. Path is the unexpanded template.
	Method string
	Path   string
	// Body is the raw response body.
	Body []byte
}

// ValidationError describes one invalid field.
type ValidationError struct {
	Code       string    `json:"code"`
	Message    string    `json:"message"`
	Path       FieldPath `json:"path"`
	Validation string    `json:"validation"`
}

// FieldPath is the dotted path to an invalid property.
type FieldPath string

// UnmarshalJSON accepts a string or an array of strings: the OpenAPI spec
// declares the former and the written documentation the latter.
func (p *FieldPath) UnmarshalJSON(data []byte) error {
	var parts []string

	if err := json.Unmarshal(data, &parts); err == nil {
		*p = FieldPath(strings.Join(parts, "."))
		return nil
	}

	var path string

	if err := json.Unmarshal(data, &path); err != nil {
		return err
	}

	*p = FieldPath(path)

	return nil
}

// Error implements error.
func (e *APIError) Error() string {
	var b strings.Builder

	fmt.Fprintf(&b, "paynow: %s %s: status %d", e.Method, e.Path, e.StatusCode)

	if e.Code != "" {
		fmt.Fprintf(&b, " (%s)", e.Code)
	}

	if e.Message != "" {
		b.WriteString(": " + e.Message)
	}

	if e.TraceID != "" {
		fmt.Fprintf(&b, " [trace %s]", e.TraceID)
	}

	return b.String()
}

// Is matches the sentinel error for the response status.
func (e *APIError) Is(target error) bool {
	if e.StatusCode >= 500 {
		return target == ErrServer
	}

	sentinel, ok := statusErrors[e.StatusCode]

	return ok && target == sentinel
}

func newAPIError(r Request, res *http.Response, body []byte) *APIError {
	apiErr := &APIError{
		StatusCode: res.StatusCode,
		Message:    http.StatusText(res.StatusCode),
		RetryAfter: parseRetryAfter(res.Header.Get("Retry-After"), time.Now()),
		Method:     r.Method,
		Path:       r.Path,
		Body:       body,
	}

	var payload struct {
		Code    string            `json:"code"`
		Message string            `json:"message"`
		TraceID string            `json:"trace_id"`
		Errors  []ValidationError `json:"errors"`
	}

	// Proxies in front of the API answer with HTML; Body keeps it for callers.
	if err := json.Unmarshal(body, &payload); err != nil {
		return apiErr
	}

	apiErr.Code = payload.Code
	apiErr.TraceID = payload.TraceID
	apiErr.Errors = payload.Errors

	if payload.Message != "" {
		apiErr.Message = payload.Message
	}

	return apiErr
}

func parseRetryAfter(value string, now time.Time) time.Duration {
	if seconds, err := strconv.Atoi(value); err == nil {
		return max(0, time.Duration(seconds)*time.Second)
	}

	at, err := http.ParseTime(value)

	if err != nil {
		return 0
	}

	return max(0, at.Sub(now))
}
