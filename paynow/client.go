package paynow

import (
	"github.com/AlesixDev/paynow-go/paynow/gameserver"
	"github.com/AlesixDev/paynow-go/paynow/management"
	"github.com/AlesixDev/paynow-go/paynow/storefront"
)

// CreateStorefrontClient returns a client for the Storefront API.
func CreateStorefrontClient(storeID string, opts ...Option) (*storefront.Client, error) {
	return storefront.New(storeID, opts...)
}

// CreateManagementClient returns a client for the Management API. The API key
// grants control of the store and must never reach a browser.
func CreateManagementClient(apiKey, storeID string, opts ...Option) (*management.Client, error) {
	return management.New(apiKey, storeID, opts...)
}

// CreateGameServerClient returns a client for the Game Server API.
func CreateGameServerClient(token string, opts ...Option) (*gameserver.Client, error) {
	return gameserver.New(token, opts...)
}
