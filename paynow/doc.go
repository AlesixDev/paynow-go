// Package paynow is an unofficial Go client for the paynow.gg API. It is not
// affiliated with, endorsed by or supported by PayNow.
//
// Create a client for the API you need:
//
//   - [CreateStorefrontClient]: products, carts, checkouts and customer data.
//   - [CreateManagementClient]: store administration with an API key.
//   - [CreateGameServerClient]: command delivery from a game server.
//
// Incoming webhooks are handled by the paynow/webhook package.
//
// Failed calls return an [*APIError], which also matches the sentinel errors
// of this package through errors.Is.
package paynow
