// Package transport implements the HTTP runtime shared by every API client.
package transport

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const (
	// ProductionBaseURL is the live PayNow API.
	ProductionBaseURL = "https://api.paynow.gg"
	// TestBaseURL is the isolated PayNow test environment.
	TestBaseURL = "https://api.canary.pn-builds.xyz"

	// DefaultTimeout bounds a whole call, including reading the response.
	DefaultTimeout = 30 * time.Second

	defaultUserAgent = "paynow-go (unofficial)"
	maxResponseBytes = 64 << 20

	headerAuthorization   = "Authorization"
	headerStoreID         = "X-Paynow-Store-Id"
	headerCustomerIP      = "X-Paynow-Customer-Ip"
	headerCustomerCountry = "X-Paynow-Customer-Countrycode"
	mediaTypeJSON         = "application/json"
)

// Scheme is the Authorization scheme a token is sent with.
type Scheme string

// Authorization schemes understood by the API.
const (
	SchemeAPIKey     Scheme = "APIKey"
	SchemeCustomer   Scheme = "Customer"
	SchemeGameServer Scheme = "Gameserver"
)

// Client performs requests. It is immutable and safe for concurrent use.
type Client struct {
	baseURL    string
	storeID    string
	userAgent  string
	timeout    time.Duration
	httpClient *http.Client

	// token is a closure so that printing the client with %+v or %#v yields a
	// function address instead of the credential.
	token  func() string
	scheme Scheme
}

// Option configures a Client.
type Option func(*Client)

// WithBaseURL overrides the API base URL.
func WithBaseURL(baseURL string) Option {
	return func(c *Client) { c.baseURL = baseURL }
}

// WithHTTPClient sets the http.Client used to send requests.
func WithHTTPClient(httpClient *http.Client) Option {
	return func(c *Client) { c.httpClient = httpClient }
}

// WithTimeout bounds each call. Zero or less disables the limit.
func WithTimeout(timeout time.Duration) Option {
	return func(c *Client) { c.timeout = timeout }
}

// WithUserAgent overrides the User-Agent header.
func WithUserAgent(userAgent string) Option {
	return func(c *Client) { c.userAgent = userAgent }
}

// New builds a Client. An empty token leaves requests unauthenticated.
func New(scheme Scheme, token, storeID string, opts ...Option) (*Client, error) {
	c := &Client{
		baseURL:    ProductionBaseURL,
		storeID:    storeID,
		userAgent:  defaultUserAgent,
		timeout:    DefaultTimeout,
		httpClient: &http.Client{},
	}
	c.setToken(scheme, token)

	for _, opt := range opts {
		opt(c)
	}

	if c.httpClient == nil {
		return nil, fmt.Errorf("%w: nil HTTP client", ErrInvalidConfig)
	}

	u, err := url.Parse(c.baseURL)

	// The URL itself is left out of the error: it may embed credentials.
	if err != nil || u.Host == "" || (u.Scheme != "https" && u.Scheme != "http") {
		return nil, fmt.Errorf("%w: base URL must be an absolute http(s) URL", ErrInvalidConfig)
	}

	c.baseURL = strings.TrimRight(c.baseURL, "/")

	return c, nil
}

// WithToken returns a copy of the client using another credential.
func (c *Client) WithToken(scheme Scheme, token string) *Client {
	clone := *c
	clone.setToken(scheme, token)

	return &clone
}

// WithStore returns a copy of the client scoped to another store.
func (c *Client) WithStore(storeID string) *Client {
	clone := *c
	clone.storeID = storeID

	return &clone
}

// StoreID returns the store the client is scoped to.
func (c *Client) StoreID() string { return c.storeID }

func (c *Client) setToken(scheme Scheme, token string) {
	c.scheme = scheme
	c.token = func() string { return token }
}

// Request describes a call. Path is a template such as "/v1/bans/{banId}".
type Request struct {
	Method string
	Path   string
	// PathValues holds name/value pairs. {storeId} is filled by the client.
	PathValues map[string]string
	// Query is nil or a pointer to a generated params struct.
	Query any
	// Body is encoded as JSON when not nil.
	Body any
}

// RequestOption customises a single call.
type RequestOption func(*requestConfig)

type requestConfig struct {
	header     http.Header
	nullFields []string
}

// WithHeader sets an extra header on a single call. It cannot replace the
// Authorization header, which always comes from the client.
func WithHeader(key, value string) RequestOption {
	return func(rc *requestConfig) { rc.header.Set(key, value) }
}

// WithCustomerIP forwards the IP address of the customer.
func WithCustomerIP(ip string) RequestOption {
	return WithHeader(headerCustomerIP, ip)
}

// WithCustomerCountry forwards the ISO 3166-1 alpha-2 country of the customer.
func WithCustomerCountry(code string) RequestOption {
	return WithHeader(headerCustomerCountry, code)
}

// WithNullFields sends the named top-level JSON body fields as explicit nulls.
func WithNullFields(names ...string) RequestOption {
	return func(rc *requestConfig) { rc.nullFields = append(rc.nullFields, names...) }
}

// Do sends the request and decodes the JSON response into out, unless out is
// nil or the response has no body.
func (c *Client) Do(ctx context.Context, r Request, out any, opts ...RequestOption) error {
	if c.timeout > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, c.timeout)
		defer cancel()
	}

	req, err := c.newRequest(ctx, r, opts)

	if err != nil {
		return fmt.Errorf("paynow: %s %s: %w", r.Method, r.Path, err)
	}

	res, err := c.httpClient.Do(req)

	if err != nil {
		// url.Error prints the full URL, which can carry gift card codes or
		// customer emails. The path template is enough to identify the call.
		var urlErr *url.Error
		if errors.As(err, &urlErr) {
			err = urlErr.Err
		}

		return fmt.Errorf("paynow: %s %s: %w", r.Method, r.Path, err)
	}

	defer res.Body.Close()

	body, err := io.ReadAll(io.LimitReader(res.Body, maxResponseBytes+1))

	if err != nil {
		return fmt.Errorf("paynow: %s %s: read response: %w", r.Method, r.Path, err)
	}

	if res.StatusCode < 200 || res.StatusCode > 299 {
		return newAPIError(r, res, c.redact(body))
	}

	if len(body) > maxResponseBytes {
		return fmt.Errorf("paynow: %s %s: %w", r.Method, r.Path, ErrResponseTooLarge)
	}

	if out == nil || len(bytes.TrimSpace(body)) == 0 {
		return nil
	}

	if err := json.Unmarshal(body, out); err != nil {
		return fmt.Errorf("paynow: %s %s: %w: %w", r.Method, r.Path, ErrInvalidResponse, err)
	}

	return nil
}

func (c *Client) newRequest(ctx context.Context, r Request, opts []RequestOption) (*http.Request, error) {
	path, err := c.expandPath(r)

	if err != nil {
		return nil, err
	}

	query, err := encodeQuery(r.Query)

	if err != nil {
		return nil, err
	}

	rc := requestConfig{header: http.Header{}}
	for _, opt := range opts {
		opt(&rc)
	}

	var body io.Reader

	if r.Body != nil {
		encoded, err := encodeBody(r.Body, rc.nullFields)

		if err != nil {
			return nil, err
		}

		body = bytes.NewReader(encoded)
	}

	target := c.baseURL + path
	if len(query) > 0 {
		target += "?" + query.Encode()
	}

	req, err := http.NewRequestWithContext(ctx, r.Method, target, body)

	if err != nil {
		return nil, fmt.Errorf("%w: malformed request", ErrInvalidRequest)
	}

	req.Header = rc.header
	req.Header.Set("Accept", mediaTypeJSON)
	req.Header.Set("User-Agent", c.userAgent)
	req.Header.Del(headerAuthorization)

	if body != nil {
		req.Header.Set("Content-Type", mediaTypeJSON)
	}

	if c.storeID != "" {
		req.Header.Set(headerStoreID, c.storeID)
	}

	if token := c.token(); token != "" {
		req.Header.Set(headerAuthorization, string(c.scheme)+" "+token)
	}

	return req, nil
}

func (c *Client) expandPath(r Request) (string, error) {
	// Without the slash, a path like "@host" would change the target host.
	if !strings.HasPrefix(r.Path, "/") {
		return "", fmt.Errorf("%w: path must start with a slash", ErrInvalidRequest)
	}

	segments := strings.Split(r.Path, "/")

	for i, segment := range segments {
		if !strings.HasPrefix(segment, "{") {
			continue
		}

		name := strings.Trim(segment, "{}")
		value, ok := r.PathValues[name]

		if !ok && name == "storeId" {
			value = c.storeID
		}

		// Dot segments would be collapsed and hit a different endpoint.
		if value == "" || value == "." || value == ".." {
			return "", fmt.Errorf("%w: invalid value for path parameter %q", ErrInvalidRequest, name)
		}

		segments[i] = url.PathEscape(value)
	}

	return strings.Join(segments, "/"), nil
}

// redact removes the credential in case a server or proxy echoes it back.
func (c *Client) redact(body []byte) []byte {
	token := c.token()

	if token == "" {
		return body
	}

	return bytes.ReplaceAll(body, []byte(token), []byte("[REDACTED]"))
}
