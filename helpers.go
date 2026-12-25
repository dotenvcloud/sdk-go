package dotenv

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"reflect"
	"strings"
	"time"
)

// apiPath joins segments under /api/v1, escaping each one. A segment that is
// empty, "." or "..", or that contains / \ ? # or %, could address a different
// endpoint (the server decodes the path before routing) and is rejected.
func apiPath(segments ...string) (string, error) {
	var b strings.Builder
	b.WriteString("/api/v1")
	for _, segment := range segments {
		if segment == "" || segment == "." || segment == ".." || strings.ContainsAny(segment, `/\?#%`) {
			return "", &ErrValidation{Errors: map[string]string{"path": fmt.Sprintf("invalid path segment %q", segment)}}
		}
		b.WriteString("/")
		b.WriteString(url.PathEscape(segment))
	}
	return b.String(), nil
}

// addOptions adds query parameters to a URL
func addOptions(s string, opts *ListOptions) string {
	if opts == nil {
		return s
	}

	u, _ := url.Parse(s)
	q := u.Query()

	if opts.Page > 0 {
		q.Set("page", fmt.Sprintf("%d", opts.Page))
	}
	if opts.PerPage > 0 {
		q.Set("per_page", fmt.Sprintf("%d", opts.PerPage))
	}
	if opts.Sort != "" {
		q.Set("sort", opts.Sort)
	}

	for k, v := range opts.Filter {
		q.Set(fmt.Sprintf("filter[%s]", k), v)
	}

	u.RawQuery = q.Encode()
	return u.String()
}

// mapToStruct converts a map to a struct using JSON marshal/unmarshal
func mapToStruct(m map[string]any, v any) error {
	// Handle time fields specially
	rv := reflect.ValueOf(v).Elem()
	rt := rv.Type()

	for i := 0; i < rt.NumField(); i++ {
		field := rt.Field(i)
		jsonTag := field.Tag.Get("json")
		if jsonTag == "" {
			continue
		}

		// Get the JSON field name
		jsonFieldName, _, _ := strings.Cut(jsonTag, ",")

		// Check if this is a time field
		if field.Type == reflect.TypeFor[time.Time]() {
			if val, ok := m[jsonFieldName]; ok {
				if strVal, ok := val.(string); ok {
					// Try parsing different time formats
					var t time.Time
					var err error

					// Try RFC3339
					t, err = time.Parse(time.RFC3339, strVal)
					if err != nil {
						// Try without timezone
						t, err = time.Parse("2006-01-02T15:04:05", strVal)
					}
					if err != nil {
						// Try date only
						t, err = time.Parse("2006-01-02", strVal)
					}

					if err == nil {
						rv.Field(i).Set(reflect.ValueOf(t))
						// Remove from map so json unmarshal doesn't try to process it
						delete(m, jsonFieldName)
					}
				}
			}
		}
	}

	// Use json marshal/unmarshal for the rest
	data, err := json.Marshal(m)
	if err != nil {
		return err
	}
	return json.Unmarshal(data, v)
}

// decodeResource fills v from a JSON:API resource object, taking the ID from
// the object and the remaining fields from its attributes.
func decodeResource(data, v any) error {
	obj, ok := data.(map[string]any)
	if !ok {
		return nil
	}
	attrs, ok := obj["attributes"].(map[string]any)
	if !ok {
		return nil
	}
	if id, ok := obj["id"].(string); ok {
		attrs["id"] = id
	}
	return mapToStruct(attrs, v)
}

// decodeResourceList decodes every resource object in a JSON:API data array.
func decodeResourceList[T any](data any) ([]*T, error) {
	items, _ := data.([]any)
	out := make([]*T, 0, len(items))
	for _, item := range items {
		if _, ok := item.(map[string]any); !ok {
			continue
		}
		v := new(T)
		if err := decodeResource(item, v); err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, nil
}

// parseJSONResponse parses JSON from an HTTP response
func parseJSONResponse(resp *http.Response, v any) error {
	if resp == nil || resp.Body == nil {
		return fmt.Errorf("nil response or body")
	}
	defer resp.Body.Close()

	decoder := json.NewDecoder(resp.Body)
	return decoder.Decode(v)
}
