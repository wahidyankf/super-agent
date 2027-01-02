package engine

import (
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	contract "github.com/wahidyankf/super-agent/libs/go-retriever-contract"
	"github.com/wahidyankf/super-agent/libs/go-retriever-contract/operations"
	spec "github.com/wahidyankf/super-agent/libs/go-retriever-spec"
)

// slotPattern matches a whole path segment or a whole header value that names a parameter, such as {id}.
var slotPattern = regexp.MustCompile(`^\{([a-z][a-zA-Z0-9_]*)\}$`)

// bodySlotPattern matches a whole string of a body that names a parameter, such as {{title}}.
var bodySlotPattern = regexp.MustCompile(`^\{\{([a-z][a-zA-Z0-9_]*)\}\}$`)

// request is one request ready to send: the method, the target path with its query, the headers that the spec sets,
// and the JSON body when the operation has one. The engine adds the authorization and accept headers when it sends.
type request struct {
	method string
	target string
	header http.Header
	body   []byte
}

// renderRequest builds the request of one operation from its validated arguments. The path slots and the query are
// encoded, a header value is checked, and extra replaces the query values of the same name, which is how the paging
// reads set their offset and cursor.
func renderRequest(basePath string, operation spec.Operation, args contract.Args, extra url.Values) (request, error) {
	vals := args.Values()
	path, err := renderPath(operation.Path, vals)
	if err != nil {
		return request{}, err
	}
	header, err := renderHeaders(operation.Headers, vals)
	if err != nil {
		return request{}, err
	}
	body, err := renderBody(operation, vals)
	if err != nil {
		return request{}, err
	}
	query := url.Values{}
	for _, p := range operation.Params {
		if p.In != "query" {
			continue
		}
		if v, ok := vals[p.Name]; ok {
			query.Set(queryWireKey(p), textOf(v))
		}
	}
	for name, values := range extra {
		query[name] = append([]string(nil), values...)
	}
	target := basePath + path
	if enc := query.Encode(); enc != "" {
		target += "?" + enc
	}
	return request{method: operation.Method, target: target, header: header, body: body}, nil
}

// renderPath fills the slots of a path template. A slot is one whole segment, and its value is one segment too: a value
// that would add a segment, leave its segment, or hold a control character is refused.
func renderPath(template string, vals map[string]any) (string, error) {
	segs := strings.Split(template, "/")
	for index, seg := range segs {
		if m := slotPattern.FindStringSubmatch(seg); m != nil {
			v, ok := vals[m[1]]
			if !ok {
				return "", contract.ErrMissingArgument
			}
			text := textOf(v)
			if err := checkSegment(text); err != nil {
				return "", err
			}
			segs[index] = url.PathEscape(text)
			continue
		}
		if strings.ContainsAny(seg, "{}") {
			return "", fmt.Errorf("%w: a path slot must fill one whole segment", spec.ErrInvalid)
		}
	}
	return strings.Join(segs, "/"), nil
}

// checkSegment refuses a value that cannot be one path segment: an empty value, a dot segment, a separator, an escape
// character, a control character, or text that is not UTF-8.
func checkSegment(segment string) error {
	if segment == "" || segment == "." || segment == ".." {
		return contract.ErrInvalidID
	}
	if strings.ContainsAny(segment, `/\%`) || !utf8.ValidString(segment) {
		return contract.ErrInvalidID
	}
	for _, r := range segment {
		if unicode.IsControl(r) {
			return contract.ErrInvalidID
		}
	}
	return nil
}

// renderHeaders returns the headers that the spec sets. A constant is sent as it is. A whole {name} slot takes the
// value of its parameter, and a slot with no value is left out. A value with a control character is refused.
func renderHeaders(headers map[string]string, vals map[string]any) (http.Header, error) {
	header := http.Header{}
	for name, value := range headers {
		if m := slotPattern.FindStringSubmatch(value); m != nil {
			v, ok := vals[m[1]]
			if !ok {
				continue
			}
			text := textOf(v)
			if !headerSafe(text) {
				return nil, ErrInvalidHeader
			}
			header.Set(name, text)
			continue
		}
		if !headerSafe(value) {
			return nil, ErrInvalidHeader
		}
		header.Set(name, value)
	}
	return header, nil
}

// headerSafe reports whether a header value is UTF-8 and holds no control character except the tab.
func headerSafe(s string) bool {
	if !utf8.ValidString(s) {
		return false
	}
	for _, r := range s {
		if r != '\t' && unicode.IsControl(r) {
			return false
		}
	}
	return true
}

// renderBody builds the JSON body of an operation. A string that is exactly {{name}} takes the value of its parameter,
// and a parameter with no value leaves its key out. A string with a slot inside other text stays as it is. The
// encoder escapes every value, so a value never changes the shape of the body. The body of a POST read is also checked once
// it is rendered: it is at most spec.MaxPostBodyBytes, and it nests at most spec.MaxPostBodyDepth levels, so a list that a
// slot fills counts. A body over either limit is ErrBodyLimit, and no request is built from it.
func renderBody(operation spec.Operation, vals map[string]any) ([]byte, error) {
	if operation.Body == nil {
		return nil, nil
	}
	out, _ := renderValue(operation.Body, vals)
	raw, err := json.Marshal(out)
	if err != nil {
		return nil, fmt.Errorf("the body could not be encoded: %w", err)
	}
	if operation.ReadOverPost {
		if err := checkPostBody(raw); err != nil {
			return nil, err
		}
	}
	return raw, nil
}

// checkPostBody refuses the rendered body of a POST read that is over the size limit or nests over the depth limit. The
// depth is read from the JSON text, so every list and object the slots add is counted.
func checkPostBody(raw []byte) error {
	if len(raw) > spec.MaxPostBodyBytes {
		return ErrBodyLimit
	}
	var decoded any
	if err := json.Unmarshal(raw, &decoded); err != nil {
		return fmt.Errorf("the body could not be decoded: %w", err)
	}
	if spec.BodyDepth(decoded) > spec.MaxPostBodyDepth {
		return ErrBodyLimit
	}
	return nil
}

// renderValue renders one node of a body. It returns false when the node is a slot with no value.
func renderValue(v any, vals map[string]any) (any, bool) {
	switch typed := v.(type) {
	case string:
		if m := bodySlotPattern.FindStringSubmatch(typed); m != nil {
			val, ok := vals[m[1]]
			return val, ok
		}
		return typed, true
	case map[string]any:
		out := make(map[string]any, len(typed))
		for k, item := range typed {
			if val, ok := renderValue(item, vals); ok {
				out[k] = val
			}
		}
		return out, true
	case []any:
		out := make([]any, 0, len(typed))
		for _, item := range typed {
			if val, ok := renderValue(item, vals); ok {
				out = append(out, val)
			}
		}
		return out, true
	default:
		return typed, true
	}
}

// queryWireKey returns the key a query parameter travels under: its alias when it names one, and its name
// otherwise. The stub replay and the examples bind by parameter name, so only the wire changes.
func queryWireKey(p spec.Param) string {
	if p.QueryKey != "" {
		return p.QueryKey
	}
	return p.Name
}

// pageWireKey returns the wire key of the named query parameter of an operation: its alias when it names one, and
// its name otherwise. A pagination rule names parameters by catalog name, while the wire carries the alias.
func pageWireKey(o spec.Operation, name string) string {
	for _, p := range o.Params {
		if p.Name == name && p.QueryKey != "" {
			return p.QueryKey
		}
	}
	return name
}

// textOf returns the text of an argument value, as it travels in a query or a header.
func textOf(v any) string {
	switch typed := v.(type) {
	case string:
		return typed
	case int:
		return strconv.Itoa(typed)
	case bool:
		return strconv.FormatBool(typed)
	case []string:
		return strings.Join(typed, ",")
	default:
		return fmt.Sprint(typed)
	}
}

// ExampleTarget returns the method and the target that a read example of the spec sends. The replay stub uses it to
// key each canned reply, so a test sees the same request that the engine would send. It binds the example request with
// the rules of the operation catalog, so an example that the catalog would refuse is refused here too.
func ExampleTarget(model *spec.Spec, operation spec.Operation, values map[string]any) (string, string, error) {
	raw := make(map[string]any, len(values))
	for k, v := range values {
		raw[k] = plainValue(v)
	}
	args, err := operations.Bind(rowOf(operation), raw)
	if err != nil {
		return "", "", err
	}
	req, err := renderRequest(model.Endpoint.BasePath, operation, args, nil)
	if err != nil {
		return "", "", err
	}
	return req.method, req.target, nil
}

// rowOf returns the catalog row that the binder checks an operation of the spec with. A parameter with no minimum or
// maximum takes the widest range, which only an Int parameter reads.
func rowOf(o spec.Operation) operations.Row {
	row := operations.Row{ID: contract.OperationID(o.ID), Summary: o.Summary}
	for _, specParam := range o.Params {
		param := operations.Param{
			Name:     specParam.Name,
			Kind:     operations.Kind(specParam.Type),
			Required: specParam.Required || specParam.In == "path",
			Min:      math.MinInt,
			Max:      math.MaxInt,
			Values:   specParam.Values,
			Help:     specParam.Help,
		}
		if specParam.Default != nil {
			param.Default = plainValue(specParam.Default)
		}
		if specParam.Min != nil {
			param.Min = *specParam.Min
		}
		if specParam.Max != nil {
			param.Max = *specParam.Max
		}
		row.Params = append(row.Params, param)
	}
	return row
}
