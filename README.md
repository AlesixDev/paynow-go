<p align="center">
  <img src=".github/go.svg" alt="Go" width="120" />
</p>

<h1 align="center">paynow-go</h1>

<p align="center">
  An unofficial Go client for the paynow.gg API.
</p>

<p align="center">
  <a href="https://pkg.go.dev/github.com/AlesixDev/paynow-go"><img src="https://pkg.go.dev/badge/github.com/AlesixDev/paynow-go.svg" alt="Go Reference" /></a>
  <img src="https://img.shields.io/badge/go-1.23%2B-00ADD8" alt="Go 1.23+" />
  <a href="LICENSE"><img src="https://img.shields.io/badge/license-MIT-lightgrey" alt="License" /></a>
</p>

<p align="center">
  <a href="#getting-started"><b>Getting started</b></a> ·
  <a href="examples/nethttp">Example</a> ·
  <a href="https://docs.paynow.gg">PayNow docs</a>
</p>

> [!IMPORTANT]
> This project is not affiliated with, endorsed by or supported by PayNow.

## <img src=".github/icons/terminal.svg" width="20" height="20" alt="" /> Overview

paynow-go covers the Storefront, Management and Game Server APIs and verifies webhooks,
with typed requests, responses and events.

- **Familiar names.** Methods match the official TypeScript SDK: `management.bans.getBans`
  is `client.Bans.GetBans`, so the PayNow documentation applies as is.
- **No dependencies.** Only the standard library.
- **Careful with secrets.** API keys and tokens never appear in errors or printed clients.

## <img src=".github/icons/grid.svg" width="20" height="20" alt="" /> Features

| Area | What's included |
|---|---|
| **Management** | 270 operations: products, orders, customers, checkouts, subscriptions, coupons, gift cards, delivery, stats, webstore and more |
| **Storefront** | 23 operations: products, tags, carts, checkouts, customer sign-in, orders and subscriptions |
| **Game Server** | 7 operations: command queue, acknowledgement, events and server linking |
| **Webhooks** | 20 typed events · HMAC signature and replay protection · ready-made `http.Handler` · signing helper for tests |
| **Errors** | `errors.Is` sentinels by status · `errors.As` for code, trace ID, validation errors and `Retry-After` |
| **Pagination** | `Iter` variants that walk every page with `range` |
| **Configuration** | Custom `http.Client`, timeout, base URL and user agent · per-call headers and customer IP |

Endpoints that PayNow marks as deprecated are left out. `client.Do` calls anything the
library does not model.

## <img src=".github/icons/download.svg" width="20" height="20" alt="" /> Getting started

```sh
go get github.com/AlesixDev/paynow-go
```

### Create a checkout

From a backend, with an API key:

```go
client, err := paynow.CreateManagementClient(
	os.Getenv("PAYNOW_API_KEY"),
	os.Getenv("PAYNOW_STORE_ID"),
)

if err != nil {
	return err
}

session, err := client.Checkout.CreateCheckoutSession(ctx, management.CreateCheckoutSessionManagementDto{
	CustomerID: customerID,
	Lines: []management.CreateCheckoutSessionLineManagementDto{
		{
			ProductID: paynow.Ptr(productID),
			Quantity:  1,
		},
	},
})

if err != nil {
	return err
}

// Send the customer to the PayNow checkout.
http.Redirect(w, r, session.URL, http.StatusSeeOther)
```

An API key grants control of the store. Never ship one to a browser.

### Storefront

Public data only needs the store ID. Carts, orders and checkouts act on behalf of a customer:

```go
store, err := paynow.CreateStorefrontClient(os.Getenv("PAYNOW_STORE_ID"))

if err != nil {
	return err
}

// Public data: no customer needed.
products, err := store.Products.GetStorefrontProducts(ctx, nil)

if err != nil {
	return err
}

// WithCustomerToken returns a copy, so one base client can serve every customer.
customer := store.WithCustomerToken(customerToken)

cart, err := customer.Cart.GetCart(ctx, nil, paynow.WithCustomerIP(customerIP))
```

PayNow requires the customer's IP address on storefront calls made from a server.

### Receive webhooks

```go
// Runs only after the signature and timestamp have been verified.
onEvent := func(ctx context.Context, event *webhook.Event) error {
	switch body := event.Body.(type) {
	case *webhook.OrderCompletedBody:
		return deliver(ctx, event.ID, body)

	case *webhook.RefundBody:
		return revoke(ctx, event.ID, body)
	}

	// Acknowledge the events you don't handle, or PayNow will retry them.
	return nil
}

handler, err := webhook.NewHandler(os.Getenv("PAYNOW_WEBHOOK_SECRET"), onEvent)

if err != nil {
	return err
}

http.Handle("/webhooks/paynow", handler)
```

Returning an error answers with a 500, so PayNow retries. The same event can arrive more
than once: store `event.ID` and skip duplicates.

### Handle errors

```go
ban, err := client.Bans.GetBan(ctx, banID)

// Match by kind of failure.
if errors.Is(err, paynow.ErrNotFound) {
	return nil
}

// Or read the details sent by the API.
var apiErr *paynow.APIError

if errors.As(err, &apiErr) {
	log.Printf("status %d, code %s, trace %s", apiErr.StatusCode, apiErr.Code, apiErr.TraceID)
}
```

### Walk every page

```go
params := &management.OrdersGetOrdersParams{
	CustomerID: paynow.Ptr(customerID),
}

// Pages are requested as the loop advances.
for order, err := range client.Orders.GetOrdersIter(ctx, params) {
	if err != nil {
		return err
	}

	fmt.Println(order.ID, order.Status)
}
```

### Update part of a resource

Optional fields are pointers, and unset ones are not sent:

```go
// Only the name changes.
tag, err := client.Tags.UpdateTag(ctx, tagID, management.UpsertTagRequestDto{
	Name: paynow.Ptr("VIP"),
})

// WithNullFields sends an explicit null.
tag, err = client.Tags.UpdateTag(ctx, tagID, management.UpsertTagRequestDto{},
	paynow.WithNullFields("description"),
)
```

## <img src=".github/icons/layers.svg" width="20" height="20" alt="" /> Development

```sh
go test ./...                        # unit tests, offline
go -C internal/tools run ./apigen    # regenerate from spec/
```

[`spec/README.md`](spec/README.md) explains how to update the OpenAPI documents.

### Test against PayNow

PayNow has a [test environment](https://docs.paynow.gg/guides/getting-started/test-environment/)
where no real money moves. Create a store and an API key in its
[dashboard](https://dashboard.canary.pn-builds.xyz), then run:

```sh
export PAYNOW_INTEGRATION=1
export PAYNOW_API_KEY=...
export PAYNOW_STORE_ID=...

go test ./paynow -run Integration -v
```

These tests only send `GET` requests. They check that real responses fit the generated types.

To try a purchase, run [`examples/nethttp`](examples/nethttp) with
`PAYNOW_API_BASE_URL=https://api.canary.pn-builds.xyz` and pay with the test card
`4242 4242 4242 4242`.

<details>
<summary><b>Project structure</b></summary>

```
paynow-go/
├── paynow/                # constructors, options and errors
│   ├── storefront/        # Storefront API client
│   ├── management/        # Management API client
│   ├── gameserver/        # Game Server API client
│   └── webhook/           # verification, parsing and http.Handler
├── internal/
│   ├── gen/               # models generated by oapi-codegen
│   ├── transport/         # HTTP runtime: auth, encoding, errors, pagination
│   └── tools/             # code generator, with its own go.mod
├── spec/                  # OpenAPI documents published by PayNow
├── examples/nethttp/      # runnable backend
└── testdata/              # webhook payloads for tests
```

</details>

## <img src=".github/icons/info.svg" width="20" height="20" alt="" /> License

Released under the [MIT license](LICENSE). The OpenAPI documents in `spec/` come from
[PayNow-gg/openapi](https://github.com/PayNow-gg/openapi) and are under
[PayNow's MIT license](spec/LICENSE). The icons come from Lucide (ISC).
