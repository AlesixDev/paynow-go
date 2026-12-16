package webhook

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"
)

const (
	testSecret = "test-signing-secret"
	// Computed outside Go from testdata/order_completed.json.
	knownTimestamp = "1700000000000"
	knownSignature = "raAdDBPMJ6KjabsZAmHQMol12yX3Et3fAgIx1e9Hdog="
)

func readPayload(t testing.TB) []byte {
	t.Helper()

	payload, err := os.ReadFile("../../testdata/order_completed.json")

	if err != nil {
		t.Fatal(err)
	}

	return payload
}

func TestVerifyAgainstKnownSignature(t *testing.T) {
	payload := readPayload(t)
	signedAt := time.UnixMilli(1700000000000)

	tests := map[string]struct {
		timestamp, signature string
		body                 []byte
		now                  time.Time
		want                 error
	}{
		"valid":              {knownTimestamp, knownSignature, payload, signedAt, nil},
		"at tolerance":       {knownTimestamp, knownSignature, payload, signedAt.Add(DefaultTolerance), nil},
		"too old":            {knownTimestamp, knownSignature, payload, signedAt.Add(DefaultTolerance + time.Millisecond), ErrStaleTimestamp},
		"from the future":    {knownTimestamp, knownSignature, payload, signedAt.Add(-DefaultTolerance - time.Millisecond), ErrStaleTimestamp},
		"tampered body":      {knownTimestamp, knownSignature, append([]byte(" "), payload...), signedAt, ErrInvalidSignature},
		"tampered timestamp": {"1700000000001", knownSignature, payload, signedAt, ErrInvalidSignature},
		"not base64":         {knownTimestamp, "***", payload, signedAt, ErrInvalidSignature},
		"bad timestamp":      {"soon", knownSignature, payload, signedAt, ErrInvalidTimestamp},
		"no signature":       {knownTimestamp, "", payload, signedAt, ErrMissingHeaders},
		"no timestamp":       {"", knownSignature, payload, signedAt, ErrMissingHeaders},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			v, err := NewVerifier(testSecret, 0)

			if err != nil {
				t.Fatal(err)
			}

			v.now = func() time.Time { return tt.now }

			if got := v.Verify(tt.timestamp, tt.signature, tt.body); !errors.Is(got, tt.want) {
				t.Errorf("got %v, want %v", got, tt.want)
			}
		})
	}
}

func TestInvalidConfigurationIsRejected(t *testing.T) {
	process := func(context.Context, *Event) error { return nil }

	_, noSecret := NewHandler("", process)
	_, noProcess := NewHandler(testSecret, nil)
	_, negative := NewHandler(testSecret, process, WithTolerance(-1))
	_, noBytes := NewHandler(testSecret, process, WithMaxBodyBytes(0))

	for _, err := range []error{noSecret, noProcess, negative, noBytes} {
		if !errors.Is(err, ErrInvalidConfig) {
			t.Errorf("got %v, want ErrInvalidConfig", err)
		}
	}
}

func TestVerifierDoesNotPrintSecret(t *testing.T) {
	v, _ := NewVerifier(testSecret, 0)

	if strings.Contains(fmt.Sprintf("%+v %#v", v, v), testSecret) {
		t.Error("printed Verifier contains the secret")
	}
}

func signedRequest(body []byte) *http.Request {
	r := httptest.NewRequest(http.MethodPost, "/webhooks", bytes.NewReader(body))
	timestamp, signature := Sign(testSecret, time.Now(), body)
	r.Header.Set(TimestampHeader, timestamp)
	r.Header.Set(SignatureHeader, signature)

	return r
}

func TestHandlerStatusCodes(t *testing.T) {
	payload := readPayload(t)
	unsigned := httptest.NewRequest(http.MethodPost, "/", bytes.NewReader(payload))
	forged := signedRequest(payload)
	forged.Header.Set(SignatureHeader, knownSignature)

	tests := map[string]struct {
		request    *http.Request
		processErr error
		want       int
		processed  bool
	}{
		"valid":          {signedRequest(payload), nil, http.StatusNoContent, true},
		"callback error": {signedRequest(payload), errors.New("db password leaked"), http.StatusInternalServerError, true},
		"unsigned":       {unsigned, nil, http.StatusBadRequest, false},
		"forged":         {forged, nil, http.StatusUnauthorized, false},
		"malformed":      {signedRequest([]byte("{")), nil, http.StatusBadRequest, false},
		"too large":      {signedRequest(bytes.Repeat([]byte("a"), 5000)), nil, http.StatusRequestEntityTooLarge, false},
		"wrong method":   {httptest.NewRequest(http.MethodGet, "/", nil), nil, http.StatusMethodNotAllowed, false},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			processed := false
			h, err := NewHandler(testSecret, func(context.Context, *Event) error {
				processed = true
				return tt.processErr
			}, WithMaxBodyBytes(4096))

			if err != nil {
				t.Fatal(err)
			}

			w := httptest.NewRecorder()
			h.ServeHTTP(w, tt.request)

			if w.Code != tt.want {
				t.Errorf("got status %d, want %d", w.Code, tt.want)
			}

			if processed != tt.processed {
				t.Errorf("got processed %v, want %v", processed, tt.processed)
			}

			if strings.Contains(w.Body.String(), "leaked") {
				t.Error("response exposes the callback error")
			}
		})
	}
}

func TestErrorHookReceivesRejections(t *testing.T) {
	var got error

	h, err := NewHandler(testSecret, func(context.Context, *Event) error { return nil },
		WithErrorHook(func(_ *http.Request, err error) { got = err }))

	if err != nil {
		t.Fatal(err)
	}

	h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodPost, "/", strings.NewReader("{}")))

	if !errors.Is(got, ErrMissingHeaders) {
		t.Errorf("got %v, want ErrMissingHeaders", got)
	}
}

func TestParseReturnsTypedBody(t *testing.T) {
	event, err := Parse(readPayload(t))

	if err != nil {
		t.Fatal(err)
	}

	order, ok := event.Body.(*OrderCompletedBody)

	if !ok {
		t.Fatalf("got %T, want *OrderCompletedBody", event.Body)
	}

	if event.Type != EventOrderCompleted || event.ID != "411486491630370816" || order.TotalAmount != 1500 {
		t.Errorf("got %+v with total %d", event, order.TotalAmount)
	}
}

func TestParseKeepsUnknownEvents(t *testing.T) {
	event, err := Parse([]byte(`{"event_type":"ON_SOMETHING_NEW","event_id":"1","body":{"a":1}}`))

	if err != nil {
		t.Fatal(err)
	}

	if body, ok := event.Body.(UnknownBody); !ok || string(body) != `{"a":1}` {
		t.Errorf("got %T %s", event.Body, event.Body)
	}
}

func FuzzParse(f *testing.F) {
	f.Add(readPayload(f))
	f.Add([]byte(`{"event_type":"ON_REFUND","event_id":"1","body":null}`))
	f.Add([]byte(`[]`))

	f.Fuzz(func(t *testing.T, payload []byte) {
		event, err := Parse(payload)

		if (event == nil) == (err == nil) {
			t.Errorf("got event %v with error %v", event, err)
		}

		if err != nil && !errors.Is(err, ErrInvalidPayload) {
			t.Errorf("got %v, want ErrInvalidPayload", err)
		}
	})
}
