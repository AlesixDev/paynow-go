// Command nethttp is a minimal store backend: it lists products, starts a
// checkout and receives webhooks.
//
// It reads PAYNOW_STORE_ID, PAYNOW_WEBHOOK_SECRET and, optionally,
// PAYNOW_API_BASE_URL from the environment.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"net"
	"net/http"
	"os"
	"time"

	"github.com/AlesixDev/paynow-go/paynow"
	"github.com/AlesixDev/paynow-go/paynow/storefront"
	"github.com/AlesixDev/paynow-go/paynow/webhook"
)

const (
	listenAddr      = "127.0.0.1:8080"
	maxRequestBytes = 1 << 16
)

type server struct {
	store *storefront.Client
}

func main() {
	var opts []paynow.Option

	if baseURL := os.Getenv("PAYNOW_API_BASE_URL"); baseURL != "" {
		opts = append(opts, paynow.WithBaseURL(baseURL))
	}

	store, err := paynow.CreateStorefrontClient(os.Getenv("PAYNOW_STORE_ID"), opts...)

	if err != nil {
		log.Fatal(err)
	}

	// The hook is the only place where rejected requests become visible: the
	// responses carry no details.
	webhooks, err := webhook.NewHandler(
		os.Getenv("PAYNOW_WEBHOOK_SECRET"),
		handleEvent,
		webhook.WithErrorHook(func(_ *http.Request, err error) { log.Print(err) }),
	)

	if err != nil {
		log.Fatal(err)
	}

	s := &server{store: store}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /products", s.listProducts)
	mux.HandleFunc("POST /checkout", s.createCheckout)
	mux.Handle("/webhooks/paynow", webhooks)

	srv := &http.Server{
		Addr:              listenAddr,
		Handler:           mux,
		ReadHeaderTimeout: 5 * time.Second,
	}

	log.Printf("listening on http://%s", listenAddr)
	log.Fatal(srv.ListenAndServe())
}

func (s *server) listProducts(w http.ResponseWriter, r *http.Request) {
	products, err := s.store.Products.GetStorefrontProducts(r.Context(), nil, paynow.WithCustomerIP(clientIP(r)))

	if err != nil {
		respondError(w, err)
		return
	}

	respondJSON(w, http.StatusOK, products)
}

func (s *server) createCheckout(w http.ResponseWriter, r *http.Request) {
	var in struct {
		SteamID   string `json:"steam_id"`
		ProductID string `json:"product_id"`
	}

	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxRequestBytes)).Decode(&in); err != nil {
		respondJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid JSON"})
		return
	}

	ip := paynow.WithCustomerIP(clientIP(r))

	// A real store must prove the visitor owns the account, e.g. with Steam
	// OpenID, and keep the resulting token in the session.
	auth, err := s.store.Customer.AuthenticateStorefrontCustomer(r.Context(), storefront.AuthenticateStorefrontCustomerRequestDto{
		Platform: storefront.CustomerProfilePlatformSteam,
		ID:       in.SteamID,
	}, ip)

	if err != nil {
		respondError(w, err)
		return
	}

	// A copy of the client: the shared one stays anonymous.
	customer := s.store.WithCustomerToken(auth.CustomerToken)

	session, err := customer.Checkout.CreateCheckoutSession(r.Context(), storefront.CreateCheckoutSessionRequestDto{
		Lines: []storefront.CreateCheckoutSessionLineDto{
			{
				ProductID: in.ProductID,
				Quantity:  1,
			},
		},
	}, ip)

	if err != nil {
		respondError(w, err)
		return
	}

	respondJSON(w, http.StatusOK, map[string]string{"url": session.URL})
}

// handleEvent must be idempotent: PayNow may deliver the same event twice.
func handleEvent(_ context.Context, event *webhook.Event) error {
	switch body := event.Body.(type) {
	case *webhook.OrderCompletedBody:
		log.Printf("order %s completed: %d %s", body.ID, body.TotalAmount, body.Currency)

	case *webhook.RefundBody:
		log.Printf("order %s refunded: %d %s", body.OrderID, body.Amount, body.Currency)

	default:
		log.Printf("ignored event %s", event.Type)
	}

	return nil
}

// clientIP only suits a server without a proxy in front. Behind one, read the
// header that the proxy sets, or every customer shares its address.
func clientIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)

	if err != nil {
		return r.RemoteAddr
	}

	return host
}

func respondError(w http.ResponseWriter, err error) {
	log.Print(err)

	var apiErr *paynow.APIError

	if errors.As(err, &apiErr) && errors.Is(err, paynow.ErrBadRequest) {
		respondJSON(w, http.StatusBadRequest, map[string]string{"error": apiErr.Message})
		return
	}

	respondJSON(w, http.StatusBadGateway, map[string]string{"error": "payment provider unavailable"})
}

func respondJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)

	if err := json.NewEncoder(w).Encode(body); err != nil {
		log.Print(err)
	}
}
