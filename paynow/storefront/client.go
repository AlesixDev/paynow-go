// Package storefront is the client for the PayNow Storefront (headless) API.
//
// Public data such as products and tags only needs a store ID. Carts, orders
// and checkouts act on behalf of a customer: derive a client for them with
// [Client.WithCustomerToken].
package storefront

import (
	"context"

	"github.com/AlesixDev/paynow-go/internal/transport"
)

// Option configures a Client. See the paynow package for the constructors.
type Option = transport.Option

// RequestOption customises a single call. See the paynow package for the
// constructors.
type RequestOption = transport.RequestOption

// Client calls the Storefront (headless) API. It is safe for concurrent use.
type Client struct {
	Resources

	http *transport.Client
}

// New returns a Client scoped to a store.
func New(storeID string, opts ...Option) (*Client, error) {
	if storeID == "" {
		return nil, transport.ErrMissingStoreID
	}

	http, err := transport.New(transport.SchemeCustomer, "", storeID, opts...)

	if err != nil {
		return nil, err
	}

	return fromTransport(http), nil
}

func fromTransport(http *transport.Client) *Client {
	return &Client{Resources: newResources(http), http: http}
}

// WithCustomerToken returns a copy of the client acting as a customer. The
// original is not modified, so one base client can serve many customers.
func (c *Client) WithCustomerToken(token string) *Client {
	return fromTransport(c.http.WithToken(transport.SchemeCustomer, token))
}

// Do calls an endpoint this package does not model. path may contain
// {storeId}, query is nil or a url.Values, and body and out are JSON values
// that may be nil.
func (c *Client) Do(ctx context.Context, method, path string, query, body, out any, opts ...RequestOption) error {
	req := transport.Request{Method: method, Path: path, Query: query, Body: body}

	return c.http.Do(ctx, req, out, opts...)
}
