package dsm

import (
	"encoding/json"
	"strconv"
	"strings"
)

// LenientString accepts a JSON string, integer, or float. Integers stay
// without a decimal point. Anything else is not a value.
func LenientString(raw json.RawMessage) (string, bool) {
	if len(raw) == 0 || string(raw) == "null" {
		return "", false
	}
	var s string
	if err := json.Unmarshal(raw, &s); err == nil {
		return s, true
	}
	var i int64
	if err := json.Unmarshal(raw, &i); err == nil {
		return strconv.FormatInt(i, 10), true
	}
	var f float64
	if err := json.Unmarshal(raw, &f); err == nil {
		return strconv.FormatFloat(f, 'f', -1, 64), true
	}
	return "", false
}

func strictString(raw map[string]json.RawMessage, key string) (string, error) {
	v, ok := raw[key]
	if !ok || string(v) == "null" {
		return "", nil
	}
	var s string
	if err := json.Unmarshal(v, &s); err != nil {
		return "", err
	}
	return s, nil
}

// ParseHMS converts DSM's "H:MM:SS" up_time into seconds.
// Hours may exceed 23. Anything that is not three integers is rejected.
func ParseHMS(value string) (int, bool) {
	parts := strings.Split(value, ":")
	if len(parts) != 3 {
		return 0, false
	}
	nums := [3]int{}
	for i, part := range parts {
		n, err := strconv.Atoi(part)
		if err != nil {
			return 0, false
		}
		nums[i] = n
	}
	return nums[0]*3600 + nums[1]*60 + nums[2], true
}

func jsonArray(values []string) (string, error) {
	if values == nil {
		values = []string{}
	}
	buf, err := json.Marshal(values)
	if err != nil {
		return "", err
	}
	return string(buf), nil
}

func mustJSONArray(values []string) string {
	text, err := jsonArray(values)
	if err != nil {
		return "[]"
	}
	return text
}

// RequiredList decodes a required array field inside a success payload.
// A missing data object becomes an empty slice. A data object without the key
// is invalid JSON, matching a non-optional Swift property.
func RequiredList[T any](env Envelope, key string) ([]T, error) {
	var raw map[string]json.RawMessage
	if err := DecodeData(env, &raw); err != nil {
		if DataMissing(err) {
			return []T{}, nil
		}
		return nil, err
	}
	value, ok := raw[key]
	if !ok || string(value) == "null" {
		return nil, ErrInvalidJSON
	}
	var items []T
	if err := json.Unmarshal(value, &items); err != nil {
		return nil, ErrInvalidJSON
	}
	if items == nil {
		items = []T{}
	}
	return items, nil
}
