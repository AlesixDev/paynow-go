package paynow

import (
	"net/http"
	"time"

	"github.com/AlesixDev/paynow-go/internal/transport"
)

const (
	// ProductionBaseURL is the live API, used by default.
	ProductionBaseURL = transport.ProductionBaseURL
	// TestBaseURL is the isolated test environment. It needs its own API keys
	// and stores.
	TestBaseURL = transport.TestBaseURL
	// DefaultTimeout bounds each call unless WithTimeout overrides it.
	DefaultTimeout = transport.DefaultTimeout
)

// Option configures a client.
type Option = transport.Option

// RequestOption customises a single call.
type RequestOption = transport.RequestOption

// WithBaseURL overrides the API base URL, e.g. with [TestBaseURL].
func WithBaseURL(baseURL string) Option { return transport.WithBaseURL(baseURL) }

// WithHTTPClient sets the http.Client used to send requests.
func WithHTTPClient(httpClient *http.Client) Option { return transport.WithHTTPClient(httpClient) }

// WithTimeout bounds each call, including reading the response. Zero or less
// disables the limit and leaves it to the context.
func WithTimeout(timeout time.Duration) Option { return transport.WithTimeout(timeout) }

// WithUserAgent overrides the User-Agent header.
func WithUserAgent(userAgent string) Option { return transport.WithUserAgent(userAgent) }

// WithCustomerIP forwards the IP address of the customer. PayNow requires it
// on storefront calls that are not made from the customer's browser.
func WithCustomerIP(ip string) RequestOption { return transport.WithCustomerIP(ip) }

// WithCustomerCountry forwards the ISO 3166-1 alpha-2 country of the customer.
func WithCustomerCountry(code string) RequestOption { return transport.WithCustomerCountry(code) }

// WithHeader sets an extra header on a single call. It cannot replace the
// Authorization header.
func WithHeader(key, value string) RequestOption { return transport.WithHeader(key, value) }

// WithNullFields sends the named top-level JSON body fields as explicit nulls.
// Nil pointers are omitted from the body, so this is the way to send a null in
// an update.
func WithNullFields(names ...string) RequestOption { return transport.WithNullFields(names...) }

// Ptr returns a pointer to v, for optional fields.
func Ptr[T any](v T) *T { return &v }
