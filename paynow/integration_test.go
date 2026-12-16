package paynow_test

import (
	"context"
	"errors"
	"net/http"
	"os"
	"reflect"
	"strings"
	"testing"

	"github.com/AlesixDev/paynow-go/paynow"
)

var errNotReadOnly = errors.New("integration tests only send GET requests")

// readOnlyTransport guarantees that the suite cannot modify a store, whatever
// credentials it is given.
type readOnlyTransport struct{}

func (readOnlyTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	if r.Method != http.MethodGet {
		return nil, errNotReadOnly
	}

	return http.DefaultTransport.RoundTrip(r)
}

// integrationOptions targets the test environment unless PAYNOW_API_BASE_URL
// says otherwise.
func integrationOptions(t *testing.T) []paynow.Option {
	t.Helper()

	if os.Getenv("PAYNOW_INTEGRATION") != "1" {
		t.Skip("set PAYNOW_INTEGRATION=1 to run")
	}

	baseURL := os.Getenv("PAYNOW_API_BASE_URL")

	if baseURL == "" {
		baseURL = paynow.TestBaseURL
	}

	return []paynow.Option{
		paynow.WithBaseURL(baseURL),
		paynow.WithHTTPClient(&http.Client{Transport: readOnlyTransport{}}),
	}
}

func TestIntegrationCredentials(t *testing.T) {
	opts := integrationOptions(t)
	storeID := os.Getenv("PAYNOW_STORE_ID")
	client, err := paynow.CreateManagementClient(os.Getenv("PAYNOW_API_KEY"), storeID, opts...)

	if err != nil {
		t.Fatal(err)
	}

	store, err := client.Store.GetStore(context.Background())

	if err != nil {
		t.Fatal(err)
	}

	if store.ID != storeID {
		t.Errorf("got store %s, want %s", store.ID, storeID)
	}
}

// TestIntegrationResponsesMatchModels calls every read that needs no
// arguments and fails when a real response does not fit the generated types.
// API errors are only logged: they depend on the key's permissions, the
// store's plan and endpoints that require query parameters.
func TestIntegrationResponsesMatchModels(t *testing.T) {
	opts := integrationOptions(t)
	storeID := os.Getenv("PAYNOW_STORE_ID")
	mgmt, err := paynow.CreateManagementClient(os.Getenv("PAYNOW_API_KEY"), storeID, opts...)

	if err != nil {
		t.Fatal(err)
	}

	store, err := paynow.CreateStorefrontClient(storeID, opts...)

	if err != nil {
		t.Fatal(err)
	}

	for api, resources := range map[string]any{"management": mgmt.Resources, "storefront": store.Resources} {
		t.Run(api, func(t *testing.T) { readEverything(t, reflect.ValueOf(resources)) })
	}
}

func readEverything(t *testing.T, resources reflect.Value) {
	t.Helper()

	succeeded := 0

	for i := range resources.NumField() {
		resource := resources.Field(i)

		for j := range resource.NumMethod() {
			method := resource.Type().Method(j).Name

			if strings.HasSuffix(method, "Iter") || !needsNoArguments(resource.Method(j).Type()) {
				continue
			}

			name := resources.Type().Field(i).Name + "." + method
			err := callWithDummies(resource.Method(j))

			var apiErr *paynow.APIError

			switch {
			case err == nil:
				succeeded++
				t.Logf("ok      %s", name)
			case errors.Is(err, errNotReadOnly):
			case errors.As(err, &apiErr):
				t.Logf("skipped %s: %v", name, err)
			default:
				t.Errorf("%s: %v", name, err)
			}
		}
	}

	if succeeded == 0 {
		t.Error("no call succeeded, check the credentials and the base URL")
	}

	t.Logf("%d calls succeeded", succeeded)
}

// needsNoArguments accepts methods that only take a context, optional query
// params and request options.
func needsNoArguments(fn reflect.Type) bool {
	for i := 1; i < fn.NumIn()-1; i++ {
		if fn.In(i).Kind() != reflect.Pointer {
			return false
		}
	}

	return true
}
