package dashboard

import (
	"bytes"
	"encoding/json"
	"math"
	"strconv"
	"time"
)

// The parts of an OTLP JSON export the dashboard reads.

type logsExport struct {
	ResourceLogs []struct {
		Resource  resource
		ScopeLogs []struct {
			LogRecords []logRecord
		}
	}
}

type logRecord struct {
	TimeUnixNano nanoseconds
	Body         anyValue
	EventName    string
	Attributes   attributes
	TraceID      string
}

type tracesExport struct {
	ResourceSpans []struct {
		Resource   resource
		ScopeSpans []struct {
			Spans []span
		}
	}
}

type span struct {
	TraceID           string
	SpanID            string
	ParentSpanID      string
	Name              string
	StartTimeUnixNano nanoseconds
	EndTimeUnixNano   nanoseconds
	Attributes        attributes
	Events            []spanEvent
	Status            struct{ Code any }
}

type spanEvent struct {
	Name       string     `json:"name"`
	Attributes attributes `json:"attributes"`
}

type resource struct {
	Attributes attributes
}

func (s span) isError() bool {
	return s.Status.Code == float64(2) || s.Status.Code == "STATUS_CODE_ERROR"
}

// nanoseconds since 1970. OTLP sends 64-bit integers as strings, but some exporters use numbers.
type nanoseconds int64

func (n *nanoseconds) UnmarshalJSON(data []byte) error {
	// Anything unreadable counts as zero, as one odd field shouldn't lose the batch...
	value, _ := strconv.ParseInt(string(bytes.Trim(data, `"`)), 10, 64)
	*n = nanoseconds(value)

	return nil
}

func (n nanoseconds) MarshalJSON() ([]byte, error) {
	return json.Marshal(time.Unix(0, int64(n)).UTC().Format("2006-01-02T15:04:05.000Z"))
}

// anyValue is OTLP's {"stringValue": "..."} wrapper, unwrapped.
type anyValue struct{ value any }

func (a *anyValue) UnmarshalJSON(data []byte) error {
	value, err := decode(data)
	a.value = unwrap(value)

	return err
}

// attributes is OTLP's list of typed key-value pairs, flattened into a plain map.
type attributes map[string]any

func (a *attributes) UnmarshalJSON(data []byte) error {
	var pairs []json.RawMessage
	if err := json.Unmarshal(data, &pairs); err != nil {
		return err
	}

	values := make([]any, 0, len(pairs))
	for _, pair := range pairs {
		value, err := decode(pair)
		if err != nil {
			return err
		}
		values = append(values, value)
	}
	*a = flatten(values)

	return nil
}

// over returns these attributes on top of the resource's, which describe the whole process.
func (a attributes) over(r resource) attributes {
	merged := make(attributes, len(a)+len(r.Attributes))
	for key, value := range r.Attributes {
		merged[key] = value
	}
	for key, value := range a {
		merged[key] = value
	}

	return merged
}

// text is the attribute as a string, or "" if it's missing.
func (a attributes) text(key string) string {
	switch value := a[key].(type) {
	case nil:
		return ""
	case string:
		return value
	default:
		encoded, _ := json.Marshal(value)
		return string(encoded)
	}
}

func (a attributes) float(key string) *float64 {
	value, err := strconv.ParseFloat(a.text(key), 64)
	if err != nil || math.IsNaN(value) || math.IsInf(value, 0) {
		return nil
	}

	return &value
}

func (a attributes) integer(key string) *int64 {
	if value, err := strconv.ParseInt(a.text(key), 10, 64); err == nil {
		return &value
	}
	if value := a.float(key); value != nil {
		rounded := int64(math.Round(*value))
		return &rounded
	}

	return nil
}

// nested is an attribute whose text is itself a JSON object, as tool inputs are.
func (a attributes) nested(key string) attributes {
	var object map[string]any
	if json.Unmarshal([]byte(a.text(key)), &object) != nil {
		return nil
	}

	return object
}

// decode keeps numbers as they were written, because float64 can't hold every 64-bit integer.
func decode(data []byte) (any, error) {
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.UseNumber()

	var value any
	err := decoder.Decode(&value)

	return value, err
}

func flatten(pairs []any) attributes {
	flat := make(attributes, len(pairs))
	for _, pair := range pairs {
		object, _ := pair.(map[string]any)
		if key, ok := object["key"].(string); ok {
			flat[key] = unwrap(object["value"])
		}
	}

	return flat
}

func unwrap(value any) any {
	object, ok := value.(map[string]any)
	if !ok {
		return value
	}

	for kind, inner := range object {
		switch kind {
		case "intValue":
			if text, ok := inner.(string); ok {
				if _, err := strconv.ParseInt(text, 10, 64); err == nil {
					return json.Number(text)
				}
			}
			return inner
		case "arrayValue":
			values := []any{}
			for _, item := range listOf(inner) {
				values = append(values, unwrap(item))
			}
			return values
		case "kvlistValue":
			return map[string]any(flatten(listOf(inner)))
		default:
			return inner
		}
	}

	return nil
}

func listOf(value any) []any {
	object, _ := value.(map[string]any)
	values, _ := object["values"].([]any)

	return values
}
