package paynow_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/AlesixDev/paynow-go/paynow"
	"github.com/AlesixDev/paynow-go/paynow/management"
	"github.com/AlesixDev/paynow-go/paynow/storefront"
)

const (
	testAPIKey  = "pnapi-super-secret"
	testStoreID = "411486491630370816"
)

type captured struct {
	method string
	path   string
	query  url.Values
	header http.Header
	body   string
}

// newServer answers every request with status and body, recording the last one.
func newServer(t *testing.T, status int, body string) (*httptest.Server, *captured) {
	t.Helper()

	last := &captured{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		payload, _ := io.ReadAll(r.Body)
		*last = captured{r.Method, r.URL.EscapedPath(), r.URL.Query(), r.Header, string(payload)}

		w.WriteHeader(status)
		io.WriteString(w, body)
	}))
	t.Cleanup(srv.Close)

	return srv, last
}

func newManagement(t *testing.T, baseURL string, opts ...paynow.Option) *management.Client {
	t.Helper()

	client, err := paynow.CreateManagementClient(testAPIKey, testStoreID, append(opts, paynow.WithBaseURL(baseURL))...)

	if err != nil {
		t.Fatalf("create client: %v", err)
	}

	return client
}

func TestConstructorsRejectInvalidConfiguration(t *testing.T) {
	_, noKey := paynow.CreateManagementClient("", testStoreID)
	_, noStore := paynow.CreateStorefrontClient("")
	_, noToken := paynow.CreateGameServerClient("")
	_, badURL := paynow.CreateStorefrontClient(testStoreID, paynow.WithBaseURL("api.paynow.gg"))
	_, nilHTTP := paynow.CreateStorefrontClient(testStoreID, paynow.WithHTTPClient(nil))

	if !errors.Is(noKey, paynow.ErrMissingAPIKey) {
		t.Errorf("got %v, want ErrMissingAPIKey", noKey)
	}

	for _, err := range []error{noKey, noStore, noToken, badURL, nilHTTP} {
		if !errors.Is(err, paynow.ErrInvalidConfig) {
			t.Errorf("got %v, want ErrInvalidConfig", err)
		}
	}
}

func TestManagementSendsCredentialsAndScopesToStore(t *testing.T) {
	srv, last := newServer(t, http.StatusOK, `{"id":"1","url":"https://checkout.example/1","token":"tok"}`)

	session, err := newManagement(t, srv.URL).Checkout.CreateCheckoutSession(context.Background(), management.CreateCheckoutSessionManagementDto{})

	if err != nil {
		t.Fatal(err)
	}

	if session.URL != "https://checkout.example/1" {
		t.Errorf("got URL %q", session.URL)
	}

	if got, want := last.header.Get("Authorization"), "APIKey "+testAPIKey; got != want {
		t.Errorf("got Authorization %q, want %q", got, want)
	}

	if got, want := last.path, "/v1/stores/"+testStoreID+"/checkouts"; got != want {
		t.Errorf("got path %q, want %q", got, want)
	}
}

func TestStorefrontCustomerTokenDoesNotLeakIntoBaseClient(t *testing.T) {
	srv, last := newServer(t, http.StatusOK, `{}`)
	base, err := paynow.CreateStorefrontClient(testStoreID, paynow.WithBaseURL(srv.URL))

	if err != nil {
		t.Fatal(err)
	}

	customer := base.WithCustomerToken("customer-token")

	if _, err := customer.Cart.GetCart(context.Background(), nil, paynow.WithCustomerIP("203.0.113.7")); err != nil {
		t.Fatal(err)
	}

	if got := last.header.Get("Authorization"); got != "Customer customer-token" {
		t.Errorf("got Authorization %q", got)
	}

	if got := last.header.Get("x-paynow-customer-ip"); got != "203.0.113.7" {
		t.Errorf("got customer IP %q", got)
	}

	if _, err := base.Store.GetStorefrontStore(context.Background()); err != nil {
		t.Fatal(err)
	}

	if got := last.header.Get("Authorization"); got != "" {
		t.Errorf("got Authorization %q, want none", got)
	}

	if got := last.header.Get("x-paynow-store-id"); got != testStoreID {
		t.Errorf("got store ID %q", got)
	}
}

func TestQueryEncodesEveryParameterStyle(t *testing.T) {
	srv, last := newServer(t, http.StatusNoContent, "")
	client, _ := paynow.CreateStorefrontClient(testStoreID, paynow.WithBaseURL(srv.URL))

	err := client.Cart.AddLine(context.Background(), &storefront.CartAddLineParams{
		ProductID:       "42",
		Quantity:        paynow.Ptr(int32(2)),
		CustomVariables: &map[string]string{"color": "red & blue"},
		GiftToID:        paynow.Ptr("765"),
	})

	if err != nil {
		t.Fatal(err)
	}

	want := url.Values{"product_id": {"42"}, "quantity": {"2"}, "custom_variables[color]": {"red & blue"}, "gift_to.id": {"765"}}

	if last.query.Encode() != want.Encode() {
		t.Errorf("got query %v, want %v", last.query, want)
	}

	mgmt := newManagement(t, srv.URL)
	status := []management.OrderStatus{"a", "b"}

	if _, err := mgmt.Orders.GetOrders(context.Background(), &management.OrdersGetOrdersParams{Status: &status}); err != nil {
		t.Fatal(err)
	}

	if got := last.query["status"]; len(got) != 2 || got[0] != "a" || got[1] != "b" {
		t.Errorf("got status %v, want [a b]", got)
	}
}

func TestPartialUpdateOmitsUnsetFields(t *testing.T) {
	srv, last := newServer(t, http.StatusOK, `{}`)
	client := newManagement(t, srv.URL)
	body := management.UpsertTagRequestDto{Name: paynow.Ptr("VIP")}

	if _, err := client.Tags.UpdateTag(context.Background(), "1", body); err != nil {
		t.Fatal(err)
	}

	if got, want := last.body, `{"name":"VIP"}`; got != want {
		t.Errorf("got body %s, want %s", got, want)
	}

	if _, err := client.Tags.UpdateTag(context.Background(), "1", body, paynow.WithNullFields("description")); err != nil {
		t.Fatal(err)
	}

	if got, want := last.body, `{"description":null,"name":"VIP"}`; got != want {
		t.Errorf("got body %s, want %s", got, want)
	}
}

func TestPathParametersCannotReachOtherEndpoints(t *testing.T) {
	srv, last := newServer(t, http.StatusOK, `{}`)
	client := newManagement(t, srv.URL)

	for _, id := range []string{"", ".", ".."} {
		if _, err := client.Bans.GetBan(context.Background(), id); !errors.Is(err, paynow.ErrInvalidRequest) {
			t.Errorf("ID %q: got %v, want ErrInvalidRequest", id, err)
		}
	}

	if err := client.Do(context.Background(), http.MethodGet, "@evil.example/", nil, nil, nil); !errors.Is(err, paynow.ErrInvalidRequest) {
		t.Errorf("got %v, want ErrInvalidRequest", err)
	}

	if _, err := client.Bans.GetBan(context.Background(), "../orders?x=1"); err != nil {
		t.Fatal(err)
	}

	if got, want := last.path, "/v1/stores/"+testStoreID+"/bans/..%2Forders%3Fx=1"; got != want {
		t.Errorf("got path %q, want %q", got, want)
	}
}

func TestAPIErrorIsTyped(t *testing.T) {
	srv, _ := newServer(t, http.StatusNotFound, `{"status":404,"code":"not-found","message":"No such ban","trace_id":"abc",
		"errors":[{"code":"c","message":"m","path":"a.b","validation":"v"},{"code":"c","message":"m","path":["a","b"],"validation":"v"}]}`)

	_, err := newManagement(t, srv.URL).Bans.GetBan(context.Background(), "1")

	var apiErr *paynow.APIError

	if !errors.As(err, &apiErr) {
		t.Fatalf("got %T, want *APIError", err)
	}

	if !errors.Is(err, paynow.ErrNotFound) || errors.Is(err, paynow.ErrServer) {
		t.Errorf("got wrong sentinel for %v", err)
	}

	if apiErr.StatusCode != 404 || apiErr.Code != "not-found" || apiErr.Message != "No such ban" || apiErr.TraceID != "abc" {
		t.Errorf("got %+v", apiErr)
	}

	if len(apiErr.Errors) != 2 || apiErr.Errors[0].Path != "a.b" || apiErr.Errors[1].Path != "a.b" {
		t.Errorf("got validation errors %+v", apiErr.Errors)
	}
}

func TestNonJSONErrorKeepsStatusAndRetryAfter(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Retry-After", "7")
		w.WriteHeader(http.StatusTooManyRequests)
		io.WriteString(w, "<html>slow down</html>")
	}))
	defer srv.Close()

	_, err := newManagement(t, srv.URL).Store.GetStore(context.Background())

	var apiErr *paynow.APIError

	if !errors.As(err, &apiErr) || !errors.Is(err, paynow.ErrRateLimited) {
		t.Fatalf("got %v, want a rate limit error", err)
	}

	if apiErr.RetryAfter != 7*time.Second {
		t.Errorf("got RetryAfter %v, want 7s", apiErr.RetryAfter)
	}
}

func TestAPIKeyNeverAppearsInOutput(t *testing.T) {
	srv, _ := newServer(t, http.StatusUnauthorized, `{"message":"bad key `+testAPIKey+`"}`)
	client := newManagement(t, srv.URL)
	_, apiErr := client.Store.GetStore(context.Background())

	srv.Close()
	_, netErr := client.Store.GetStore(context.Background())

	if apiErr == nil || netErr == nil {
		t.Fatal("got nil errors")
	}

	for _, v := range []any{client, *client, client.Bans, apiErr, netErr} {
		for _, format := range []string{"%v", "%+v", "%#v", "%s"} {
			if strings.Contains(fmt.Sprintf(format, v), testAPIKey) {
				t.Errorf("%s of %T contains the API key", format, v)
			}
		}
	}

	var typed *paynow.APIError

	if errors.As(apiErr, &typed) && strings.Contains(string(typed.Body), testAPIKey) {
		t.Error("APIError.Body contains the API key")
	}
}

func TestTransportErrorsOmitPathValues(t *testing.T) {
	srv, _ := newServer(t, http.StatusOK, "")
	client, _ := paynow.CreateStorefrontClient(testStoreID, paynow.WithBaseURL(srv.URL))
	srv.Close()

	_, err := client.Customer.GetStorefrontGiftCard(context.Background(), "GIFT-1234")

	if err == nil || strings.Contains(err.Error(), "GIFT-1234") {
		t.Errorf("got %v, want an error without the gift card code", err)
	}
}

func TestTimeoutAndCancellation(t *testing.T) {
	release := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { <-release }))
	defer srv.Close()
	defer close(release)

	_, err := newManagement(t, srv.URL, paynow.WithTimeout(20*time.Millisecond)).Store.GetStore(context.Background())

	if !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("got %v, want DeadlineExceeded", err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	if _, err := newManagement(t, srv.URL).Store.GetStore(ctx); !errors.Is(err, context.Canceled) {
		t.Errorf("got %v, want Canceled", err)
	}
}

func TestIteratorFollowsCursorAcrossPages(t *testing.T) {
	var cursors []string

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		after := r.URL.Query().Get("after")
		cursors = append(cursors, after)

		pages := map[string][]map[string]string{"": {{"id": "1"}, {"id": "2"}}, "2": {{"id": "3"}}}
		page := pages[after]

		if page == nil {
			page = []map[string]string{}
		}

		json.NewEncoder(w).Encode(page)
	}))
	defer srv.Close()

	params := &management.BansGetBansParams{}

	var ids []string

	for ban, err := range newManagement(t, srv.URL).Bans.GetBansIter(context.Background(), params) {
		if err != nil {
			t.Fatal(err)
		}

		ids = append(ids, ban.ID)
	}

	if got := strings.Join(ids, ","); got != "1,2,3" {
		t.Errorf("got IDs %s, want 1,2,3", got)
	}

	if got := strings.Join(cursors, ","); got != ",2,3" {
		t.Errorf("got cursors %q, want %q", got, ",2,3")
	}

	if params.After != nil || params.Limit != nil {
		t.Error("iterator modified the caller's params")
	}
}

func TestIteratorStopsOnError(t *testing.T) {
	srv, _ := newServer(t, http.StatusForbidden, `{}`)
	count := 0

	for _, err := range newManagement(t, srv.URL).Orders.GetOrdersIter(context.Background(), nil) {
		count++

		if !errors.Is(err, paynow.ErrForbidden) {
			t.Errorf("got %v, want ErrForbidden", err)
		}
	}

	if count != 1 {
		t.Errorf("got %d iterations, want 1", count)
	}
}

func TestFlakeTime(t *testing.T) {
	got, err := paynow.FlakeTime("411486491630370816")
	want := time.Date(2025, 4, 3, 10, 2, 46, 654_000_000, time.UTC)

	if err != nil || !got.Equal(want) {
		t.Errorf("got %v, %v, want %v", got, err, want)
	}

	if _, err := paynow.FlakeTime("nope"); !errors.Is(err, paynow.ErrInvalidFlakeID) {
		t.Errorf("got %v, want ErrInvalidFlakeID", err)
	}
}
