package transport

import (
	"encoding/json"
	"fmt"
	"net/url"
	"reflect"
	"strings"
	"time"
)

var timeType = reflect.TypeOf(time.Time{})

func encodeBody(body any, nullFields []string) ([]byte, error) {
	encoded, err := json.Marshal(body)

	if err != nil {
		return nil, fmt.Errorf("%w: encode body: %w", ErrInvalidRequest, err)
	}

	if len(nullFields) == 0 {
		return encoded, nil
	}

	var fields map[string]json.RawMessage

	if err := json.Unmarshal(encoded, &fields); err != nil || fields == nil {
		return nil, fmt.Errorf("%w: null fields need a JSON object body", ErrInvalidRequest)
	}

	for _, name := range nullFields {
		fields[name] = json.RawMessage("null")
	}

	return json.Marshal(fields)
}

// encodeQuery reads the generated params structs through their json tags, the
// only tag the generator emits for every parameter style.
func encodeQuery(params any) (url.Values, error) {
	values := url.Values{}

	if params == nil {
		return values, nil
	}

	if raw, ok := params.(url.Values); ok {
		return raw, nil
	}

	v := reflect.ValueOf(params)

	if v.Kind() == reflect.Pointer {
		if v.IsNil() {
			return values, nil
		}

		v = v.Elem()
	}

	if v.Kind() != reflect.Struct {
		return nil, fmt.Errorf("%w: query must be a params struct or url.Values", ErrInvalidRequest)
	}

	for i := range v.NumField() {
		name, _, _ := strings.Cut(v.Type().Field(i).Tag.Get("json"), ",")
		addQuery(values, name, v.Field(i))
	}

	return values, nil
}

func addQuery(values url.Values, name string, v reflect.Value) {
	if v.Kind() == reflect.Pointer {
		if v.IsNil() {
			return
		}

		v = v.Elem()
	}

	if v.Type() == timeType {
		values.Add(name, v.Interface().(time.Time).Format(time.RFC3339Nano))
		return
	}

	switch v.Kind() {
	case reflect.Slice:
		for i := range v.Len() {
			addQuery(values, name, v.Index(i))
		}
	case reflect.Map:
		for _, key := range v.MapKeys() {
			addQuery(values, name+"["+key.String()+"]", v.MapIndex(key))
		}
	default:
		values.Add(name, fmt.Sprint(v.Interface()))
	}
}
