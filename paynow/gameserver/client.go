// Package gameserver is the client for the PayNow Game Server API.
//
// Game servers use it to fetch and acknowledge the commands customers bought.
package gameserver

import (
	"context"

	"github.com/AlesixDev/paynow-go/internal/transport"
)

// Option configures a Client. See the paynow package for the constructors.
type Option = transport.Option

// RequestOption customises a single call. See the paynow package for the
// constructors.
type RequestOption = transport.RequestOption

// Client calls the Game Server API. It is safe for concurrent use.
type Client struct {
	Resources

	http *transport.Client
}

// New returns a Client authenticated as a game server.
func New(token string, opts ...Option) (*Client, error) {
	if token == "" {
		return nil, transport.ErrMissingToken
	}

	http, err := transport.New(transport.SchemeGameServer, token, "", opts...)

	if err != nil {
		return nil, err
	}

	return fromTransport(http), nil
}

func fromTransport(http *transport.Client) *Client {
	return &Client{Resources: newResources(http), http: http}
}

// Do calls an endpoint this package does not model. path may contain
// {storeId}, query is nil or a url.Values, and body and out are JSON values
// that may be nil.
func (c *Client) Do(ctx context.Context, method, path string, query, body, out any, opts ...RequestOption) error {
	req := transport.Request{Method: method, Path: path, Query: query, Body: body}

	return c.http.Do(ctx, req, out, opts...)
}
