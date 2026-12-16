// Package management is the client for the PayNow Management API.
//
// It authenticates with an API key that controls the whole store: use it only
// from a backend.
package management

import (
	"context"

	"github.com/AlesixDev/paynow-go/internal/transport"
)

// Option configures a Client. See the paynow package for the constructors.
type Option = transport.Option

// RequestOption customises a single call. See the paynow package for the
// constructors.
type RequestOption = transport.RequestOption

// Client calls the Management API. It is safe for concurrent use.
type Client struct {
	Resources

	http *transport.Client
}

// New returns a Client scoped to a store.
func New(apiKey, storeID string, opts ...Option) (*Client, error) {
	if apiKey == "" {
		return nil, transport.ErrMissingAPIKey
	}

	if storeID == "" {
		return nil, transport.ErrMissingStoreID
	}

	http, err := transport.New(transport.SchemeAPIKey, apiKey, storeID, opts...)

	if err != nil {
		return nil, err
	}

	return fromTransport(http), nil
}

func fromTransport(http *transport.Client) *Client {
	return &Client{Resources: newResources(http), http: http}
}

// WithStore returns a copy of the client scoped to another store.
func (c *Client) WithStore(storeID string) *Client {
	return fromTransport(c.http.WithStore(storeID))
}

// Do calls an endpoint this package does not model. path may contain
// {storeId}, query is nil or a url.Values, and body and out are JSON values
// that may be nil.
func (c *Client) Do(ctx context.Context, method, path string, query, body, out any, opts ...RequestOption) error {
	req := transport.Request{Method: method, Path: path, Query: query, Body: body}

	return c.http.Do(ctx, req, out, opts...)
}
