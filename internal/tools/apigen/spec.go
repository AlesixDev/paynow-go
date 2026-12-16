package main

import (
	"fmt"
	"maps"
	"slices"
	"strings"
)

type object = map[string]any

// document is an OpenAPI document kept untyped so unknown keys survive.
type document object

var httpMethods = []string{"get", "post", "put", "patch", "delete"}

type operation struct {
	method string
	path   string
	raw    object
}

type event struct {
	name     string
	typeName string
	summary  string
}

func (d document) schemas() object {
	return d["components"].(object)["schemas"].(object)
}

// operations returns every operation in a stable order.
func (d document) operations() []operation {
	var ops []operation

	paths, _ := d["paths"].(object)

	for _, path := range slices.Sorted(maps.Keys(paths)) {
		item := paths[path].(object)

		for _, method := range httpMethods {
			raw, ok := item[method].(object)

			if !ok {
				continue
			}

			ops = append(ops, operation{method: strings.ToUpper(method), path: path, raw: raw})
		}
	}

	return ops
}

func (o operation) resource() string {
	return pascal(o.raw["tags"].([]any)[0].(string))
}

// name is the part after the controller, e.g. "Bans_GetBans" is GetBans.
func (o operation) name() string {
	_, name, _ := strings.Cut(o.raw["x-source-operation-id"].(string), "_")

	return name
}

func (o operation) params(in string) []object {
	raw, _ := o.raw["parameters"].([]any)

	var params []object

	for _, p := range raw {
		if param := p.(object); param["in"] == in {
			params = append(params, param)
		}
	}

	return params
}

// normalize rewrites the document into what the generators need and returns
// the webhook events it declares.
func (d document) normalize() ([]event, error) {
	simplify(object(d))

	for _, op := range d.operations() {
		if op.raw["deprecated"] == true {
			delete(d["paths"].(object)[op.path].(object), strings.ToLower(op.method))
			continue
		}

		id, _ := op.raw["operationId"].(string)

		if !strings.Contains(id, "_") {
			return nil, fmt.Errorf("%s %s: unexpected operation ID %q", op.method, op.path, id)
		}

		op.raw["x-source-operation-id"] = id
		op.raw["operationId"] = op.resource() + op.name()

		// The client sends the store header and exposes the customer ones as
		// request options, so they do not belong in the params structs.
		params := slices.DeleteFunc(asSlice(op.raw["parameters"]), func(p any) bool {
			return p.(object)["in"] == "header"
		})
		op.raw["parameters"] = params

		if body, ok := op.raw["requestBody"].(object); ok {
			content := body["content"].(object)
			maps.DeleteFunc(content, func(mediaType string, _ any) bool {
				return mediaType != "application/json"
			})

			if len(content) != 1 {
				return nil, fmt.Errorf("%s: no JSON request body", id)
			}
		}
	}

	return d.liftEvents()
}

// liftEvents turns the inline webhook payloads into named schemas, because
// oapi-codegen ignores the webhooks section.
func (d document) liftEvents() ([]event, error) {
	webhooks, _ := d["webhooks"].(object)

	var events []event

	for _, name := range slices.Sorted(maps.Keys(webhooks)) {
		op := webhooks[name].(object)["post"].(object)
		content := op["requestBody"].(object)["content"].(object)
		schema := content["application/json"].(object)["schema"].(object)
		body, ok := schema["properties"].(object)["body"].(object)

		if !ok {
			return nil, fmt.Errorf("event %s has no body", name)
		}

		typeName := pascal(strings.ToLower(strings.TrimPrefix(name, "ON_")))
		summary, _ := op["summary"].(string)
		body["description"] = "is the payload of " + name + "."
		d.schemas()[typeName+"Body"] = body
		events = append(events, event{name: name, typeName: typeName, summary: summary})
	}

	if len(events) == 0 {
		return nil, nil
	}

	// Replaced by the EventType constants.
	delete(d.schemas(), "WebhookEventType")
	delete(d, "webhooks")
	d["paths"] = object{}

	return events, nil
}

// simplify removes 3.1 constructs that oapi-codegen would model as unions:
// "oneOf: [X, null]" and bare null types.
func simplify(node any) {
	switch n := node.(type) {
	case []any:
		for _, child := range n {
			simplify(child)
		}
	case object:
		if n["type"] == "null" {
			delete(n, "type")
		}

		if props, ok := n["properties"].(object); ok {
			simplifyNullableRefs(n, props)
			simplifyOptionalNullables(n, props)
		}

		for _, child := range n {
			simplify(child)
		}
	}
}

func simplifyNullableRefs(schema, props object) {
	for name, raw := range props {
		prop, _ := raw.(object)
		union, ok := prop["oneOf"].([]any)

		if !ok || len(union) != 2 || union[1].(object)["type"] != "null" {
			continue
		}

		delete(prop, "oneOf")
		maps.Copy(prop, union[0].(object))

		// Optional properties become pointers, which is how null is told apart.
		schema["required"] = slices.DeleteFunc(asSlice(schema["required"]), func(r any) bool {
			return r == name
		})
	}
}

// simplifyOptionalNullables drops "null" from the type of optional properties.
// oapi-codegen gives nullable ones no omitempty, so a partial update would
// send null for, and possibly clear, every field the caller left unset.
func simplifyOptionalNullables(schema, props object) {
	required := asSlice(schema["required"])

	for name, raw := range props {
		prop, _ := raw.(object)
		types, ok := prop["type"].([]any)

		if !ok || len(types) != 2 || types[0] != "null" || slices.Contains(required, any(name)) {
			continue
		}

		prop["type"] = types[1]
	}
}

func asSlice(v any) []any {
	s, _ := v.([]any)

	return s
}

func pascal(s string) string {
	var b strings.Builder

	for _, word := range strings.FieldsFunc(s, func(r rune) bool { return r == '-' || r == '_' }) {
		b.WriteString(strings.ToUpper(word[:1]) + word[1:])
	}

	return b.String()
}
