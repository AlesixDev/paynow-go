package paynow

import "github.com/AlesixDev/paynow-go/internal/transport"

// APIError is a non-2xx response from the API. Retrieve it with errors.As.
type APIError = transport.APIError

// ValidationError describes one invalid field of an [APIError].
type ValidationError = transport.ValidationError

// Configuration errors. The specific ones also match ErrInvalidConfig.
var (
	ErrInvalidConfig  = transport.ErrInvalidConfig
	ErrMissingAPIKey  = transport.ErrMissingAPIKey
	ErrMissingStoreID = transport.ErrMissingStoreID
	ErrMissingToken   = transport.ErrMissingToken
)

// Client-side call errors.
var (
	// ErrInvalidRequest means the call was rejected before being sent.
	ErrInvalidRequest = transport.ErrInvalidRequest
	// ErrInvalidResponse means a successful response could not be decoded.
	ErrInvalidResponse = transport.ErrInvalidResponse
	// ErrResponseTooLarge means the response exceeded the size limit.
	ErrResponseTooLarge = transport.ErrResponseTooLarge
)

// Errors matched by an [APIError] according to its status code.
var (
	ErrBadRequest   = transport.ErrBadRequest // 400 and 422
	ErrUnauthorized = transport.ErrUnauthorized
	ErrForbidden    = transport.ErrForbidden
	ErrNotFound     = transport.ErrNotFound
	ErrConflict     = transport.ErrConflict
	ErrRateLimited  = transport.ErrRateLimited
	ErrServer       = transport.ErrServer // any 5xx
)
