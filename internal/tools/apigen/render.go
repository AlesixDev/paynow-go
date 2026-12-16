package main

import (
	"fmt"
	"maps"
	"slices"
	"strings"
)

// defaultPageSize applies when the spec declares no maximum for "limit".
const defaultPageSize = 100

// renderResources emits the Client struct fields and one method per operation.
func renderResources(pkg string, doc document, m *models) (string, int, error) {
	byResource := map[string][]operation{}
	ops := doc.operations()

	for _, op := range ops {
		byResource[op.resource()] = append(byResource[op.resource()], op)
	}

	var body strings.Builder

	names := slices.Sorted(maps.Keys(byResource))

	body.WriteString("// Resources groups the API operations by tag.\ntype Resources struct {\n")

	for _, name := range names {
		fmt.Fprintf(&body, "%s *%sResource\n", name, name)
	}

	body.WriteString("}\n\nfunc newResources(http *transport.Client) Resources {\nreturn Resources{\n")

	for _, name := range names {
		fmt.Fprintf(&body, "%s: &%sResource{http: http},\n", name, name)
	}

	body.WriteString("}\n}\n\n")

	for _, name := range names {
		fmt.Fprintf(&body, "// %sResource holds the %q operations.\ntype %sResource struct {\nhttp *transport.Client\n}\n\n",
			name, byResource[name][0].raw["tags"].([]any)[0], name)

		seen := map[string]bool{}

		for _, op := range byResource[name] {
			if seen[op.name()] {
				return "", 0, fmt.Errorf("duplicate method %s.%s", name, op.name())
			}

			seen[op.name()] = true

			if err := renderOperation(&body, op, doc, m); err != nil {
				return "", 0, fmt.Errorf("%s.%s: %w", name, op.name(), err)
			}
		}
	}

	var head strings.Builder

	fmt.Fprintf(&head, "package %s\n\nimport (\n\"context\"\n", pkg)

	if strings.Contains(body.String(), "iter.Seq2") {
		head.WriteString("\"iter\"\n")
	}

	if strings.Contains(body.String(), "strconv.") {
		head.WriteString("\"strconv\"\n")
	}

	fmt.Fprintf(&head, "\n%q\n)\n\n", modulePath+"/internal/transport")

	return head.String() + body.String(), len(ops), nil
}

type signature struct {
	args       []string // declarations after ctx
	names      []string // the same arguments as passed in a call
	pathValues []string
	params     string
	hasBody    bool
}

func renderOperation(b *strings.Builder, op operation, doc document, m *models) error {
	sig, err := buildSignature(op, m)

	if err != nil {
		return err
	}

	out, isModel, err := responseType(op, m)

	if err != nil {
		return err
	}

	result := "error"

	if out != "" {
		result = "(" + out + ", error)"
	}

	if isModel {
		result = "(*" + out + ", error)"
	}

	args := strings.Join(append(append([]string{"ctx context.Context"}, sig.args...), "opts ...RequestOption"), ", ")
	receiver := op.resource() + "Resource"

	b.WriteString(operationDoc(op))
	fmt.Fprintf(b, "func (r *%s) %s(%s) %s {\n", receiver, op.name(), args, result)
	fmt.Fprintf(b, "req := transport.Request{\nMethod: %q,\nPath: %q,\n", op.method, op.path)

	if len(sig.pathValues) > 0 {
		fmt.Fprintf(b, "PathValues: map[string]string{%s},\n", strings.Join(sig.pathValues, ", "))
	}

	if sig.params != "" {
		b.WriteString("Query: params,\n")
	}

	if sig.hasBody {
		b.WriteString("Body: body,\n")
	}

	b.WriteString("}\n\n")

	switch {
	case out == "":
		b.WriteString("return r.http.Do(ctx, req, nil, opts...)\n}\n\n")
	case isModel:
		fmt.Fprintf(b, "var out %s\n\nif err := r.http.Do(ctx, req, &out, opts...); err != nil {\nreturn nil, err\n}\n\nreturn &out, nil\n}\n\n", out)
	default:
		fmt.Fprintf(b, "var out %s\n\nif err := r.http.Do(ctx, req, &out, opts...); err != nil {\nreturn nil, err\n}\n\nreturn out, nil\n}\n\n", out)
	}

	renderIterator(b, op, doc, sig, out)

	return nil
}

func buildSignature(op operation, m *models) (signature, error) {
	var sig signature

	for _, p := range op.params("path") {
		name := p["name"].(string)

		if name == "storeId" {
			continue
		}

		arg := strings.TrimSuffix(name, "Id")

		if arg != name {
			arg += "ID"
		}

		schema := p["schema"].(object)

		if schema["type"] == "integer" {
			sig.args = append(sig.args, arg+" int64")
			sig.pathValues = append(sig.pathValues, fmt.Sprintf("%q: strconv.FormatInt(%s, 10)", name, arg))
		} else {
			sig.args = append(sig.args, arg+" string")
			sig.pathValues = append(sig.pathValues, fmt.Sprintf("%q: %s", name, arg))
		}

		sig.names = append(sig.names, arg)
	}

	if len(op.params("query")) > 0 {
		params, err := m.resolve(op.raw["operationId"].(string) + "Params")

		if err != nil {
			return sig, err
		}

		sig.params = params
		sig.args = append(sig.args, "params *"+params)
	}

	if body, ok := op.raw["requestBody"].(object); ok {
		goName, _, err := goType(jsonSchema(body), m)

		if err != nil {
			return sig, err
		}

		sig.hasBody = true
		sig.args = append(sig.args, "body "+goName)
	}

	return sig, nil
}

// renderIterator adds a <Method>Iter for endpoints paginated by item ID.
func renderIterator(b *strings.Builder, op operation, doc document, sig signature, out string) {
	query := map[string]bool{}
	pageSize := defaultPageSize

	for _, p := range op.params("query") {
		query[p["name"].(string)] = true

		if maximum, ok := p["schema"].(object)["maximum"].(float64); ok && p["name"] == "limit" {
			pageSize = int(maximum)
		}
	}

	if !query["after"] || !query["limit"] || !strings.HasPrefix(out, "[]") || sig.hasBody {
		return
	}

	content := op.raw["responses"].(object)["200"].(object)
	ref, _ := jsonSchema(content)["items"].(object)["$ref"].(string)
	schema, _ := doc.schemas()[refName(ref)].(object)
	props, _ := schema["properties"].(object)

	if props["id"] == nil || !slices.Contains(asSlice(schema["required"]), any("id")) {
		return
	}

	item := strings.TrimPrefix(out, "[]")
	args := strings.Join(append(append([]string{"ctx context.Context"}, sig.args...), "opts ...RequestOption"), ", ")
	call := strings.Join(append(append([]string{"ctx"}, sig.names...), "&page", "opts..."), ", ")

	fmt.Fprintf(b, "// %sIter iterates over every page of [%sResource.%s], starting at\n// params.After. Iteration stops at the first error.\n", op.name(), op.resource(), op.name())
	fmt.Fprintf(b, "func (r *%sResource) %sIter(%s) iter.Seq2[%s, error] {\n", op.resource(), op.name(), args, item)
	fmt.Fprintf(b, `var page %s

if params != nil {
	page = *params
}

if page.Limit == nil {
	limit := int32(%d)
	page.Limit = &limit
}

return transport.Paginate(page.After, func(item %s) string { return item.ID }, func(after *string) ([]%s, error) {
	page := page
	page.After = after

	return r.%s(%s)
})
}

`, sig.params, pageSize, item, item, op.name(), call)
}

func responseType(op operation, m *models) (string, bool, error) {
	responses := op.raw["responses"].(object)

	for _, status := range []string{"200", "201"} {
		res, ok := responses[status].(object)

		if !ok {
			continue
		}

		schema := jsonSchema(res)

		if schema == nil {
			return "", false, fmt.Errorf("response %s is not JSON", status)
		}

		return goType(schema, m)
	}

	if responses["204"] == nil {
		return "", false, fmt.Errorf("no success response")
	}

	return "", false, nil
}

func jsonSchema(node object) object {
	content, _ := node["content"].(object)
	media, _ := content["application/json"].(object)
	schema, _ := media["schema"].(object)

	return schema
}

func refName(ref string) string {
	return ref[strings.LastIndex(ref, "/")+1:]
}

// goType maps a schema used directly in an operation. The flag reports a
// named model, which is returned by pointer.
func goType(schema object, m *models) (string, bool, error) {
	if ref, ok := schema["$ref"].(string); ok {
		name, err := m.resolve(refName(ref))

		return name, true, err
	}

	if schema["type"] == "array" {
		item, _, err := goType(schema["items"].(object), m)

		return "[]" + item, false, err
	}

	if values, ok := schema["additionalProperties"].(object); ok {
		value, _, err := goType(values, m)

		return "map[string]" + value, false, err
	}

	switch schema["type"] {
	case nil:
		return "any", false, nil
	case "string":
		return "string", false, nil
	case "boolean":
		return "bool", false, nil
	case "integer":
		return "int64", false, nil
	}

	return "", false, fmt.Errorf("unsupported inline schema %v", schema)
}

func operationDoc(op operation) string {
	summary, _ := op.raw["summary"].(string)
	description, _ := op.raw["description"].(string)

	text := op.name() + ": " + strings.TrimSpace(summary)

	if description = strings.TrimSpace(description); description != "" && description != summary {
		text += "\n\n" + description
	}

	return comment(text + "\n\n" + op.method + " " + op.path)
}

func renderEvents(events []event) string {
	var b strings.Builder

	b.WriteString("package webhook\n\n// Event types.\nconst (\n")

	for _, e := range events {
		fmt.Fprintf(&b, "// Event%s: %s.\nEvent%s EventType = %q\n", e.typeName, strings.TrimSuffix(e.summary, "."), e.typeName, e.name)
	}

	b.WriteString(")\n\n// newBody returns a pointer to the payload type of a known event, or nil.\nfunc newBody(eventType EventType) any {\nswitch eventType {\n")

	for _, e := range events {
		fmt.Fprintf(&b, "case Event%s:\nreturn new(%sBody)\n", e.typeName, e.typeName)
	}

	b.WriteString("}\n\nreturn nil\n}\n")

	return b.String()
}
