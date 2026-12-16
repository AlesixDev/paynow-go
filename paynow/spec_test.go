package paynow_test

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"reflect"
	"regexp"
	"strings"
	"testing"

	"github.com/AlesixDev/paynow-go/paynow"
)

// TestEveryOperationMatchesSpec calls each generated method through reflection
// and checks that together they hit every non-deprecated operation once.
func TestEveryOperationMatchesSpec(t *testing.T) {
	var method, path string

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.Copy(io.Discard, r.Body)
		method, path = r.Method, r.URL.Path
		w.WriteHeader(http.StatusNoContent)
	}))
	defer srv.Close()

	base := paynow.WithBaseURL(srv.URL)
	store, _ := paynow.CreateStorefrontClient("7", base)
	mgmt, _ := paynow.CreateManagementClient("key", "7", base)
	game, _ := paynow.CreateGameServerClient("token", base)

	for spec, resources := range map[string]any{
		"storefront-api": store.Resources,
		"management-api": mgmt.Resources,
		"gameserver-api": game.Resources,
	} {
		t.Run(spec, func(t *testing.T) {
			pending := readOperations(t, spec)
			v := reflect.ValueOf(resources)

			for i := range v.NumField() {
				resource := v.Field(i)

				for j := range resource.NumMethod() {
					name := v.Type().Field(i).Name + "." + resource.Type().Method(j).Name

					if strings.HasSuffix(name, "Iter") {
						continue
					}

					if err := callWithDummies(resource.Method(j)); err != nil {
						t.Errorf("%s: %v", name, err)
						continue
					}

					if !consume(pending, method, path) {
						t.Errorf("%s: %s %s is not a pending spec operation", name, method, path)
					}
				}
			}

			for op := range pending {
				t.Errorf("no method for %s", op)
			}
		})
	}
}

func readOperations(t *testing.T, spec string) map[string]*regexp.Regexp {
	t.Helper()

	raw, err := os.ReadFile("../spec/" + spec + ".json")

	if err != nil {
		t.Fatal(err)
	}

	var doc struct {
		Paths map[string]map[string]struct {
			Deprecated bool `json:"deprecated"`
		} `json:"paths"`
	}

	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}

	ops := map[string]*regexp.Regexp{}
	param := regexp.MustCompile(`\{\w+\}`)

	for path, item := range doc.Paths {
		for method, op := range item {
			if op.Deprecated {
				continue
			}

			// Dummy arguments are always "7", which no literal segment equals.
			ops[strings.ToUpper(method)+" "+path] = regexp.MustCompile("^" + param.ReplaceAllString(path, "7") + "$")
		}
	}

	return ops
}

func consume(pending map[string]*regexp.Regexp, method, path string) bool {
	for op, pattern := range pending {
		if strings.HasPrefix(op, method+" ") && pattern.MatchString(path) {
			delete(pending, op)
			return true
		}
	}

	return false
}

func callWithDummies(fn reflect.Value) error {
	args := []reflect.Value{reflect.ValueOf(context.Background())}

	for i := 1; i < fn.Type().NumIn()-1; i++ {
		arg := reflect.New(fn.Type().In(i)).Elem()

		switch arg.Kind() {
		case reflect.String:
			arg.SetString("7")
		case reflect.Int64:
			arg.SetInt(7)
		}

		args = append(args, arg)
	}

	out := fn.Call(args)
	err, _ := out[len(out)-1].Interface().(error)

	return err
}
