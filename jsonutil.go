package main

import (
	"encoding/json"
	"math"
	"strconv"
	"strings"
	"time"
)

// flexNumber accepts JSON numbers and numeric strings. MiniMax counters have
// appeared as both encodings.
type flexNumber float64

func (n *flexNumber) UnmarshalJSON(raw []byte) error {
	text := strings.TrimSpace(string(raw))
	if text == "" || text == "null" {
		*n = 0
		return nil
	}
	text = strings.Trim(text, `"`)
	value, err := strconv.ParseFloat(text, 64)
	if err != nil {
		return err
	}
	*n = flexNumber(value)
	return nil
}

func flexFloat(n flexNumber) float64 { return float64(n) }

func optNumber(value *flexNumber) (float64, bool) {
	if value == nil {
		return 0, false
	}
	v := float64(*value)
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return 0, false
	}
	return v, true
}

// flexTimestamp handles the mixed expiry formats used by the OAuth endpoints:
// absolute milliseconds, absolute seconds, or a relative duration in seconds.
func flexTimestamp(n flexNumber, now time.Time) time.Time {
	v := float64(n)
	if math.IsNaN(v) || math.IsInf(v, 0) || v <= 0 {
		return time.Time{}
	}
	switch {
	case v >= 1e12:
		return time.UnixMilli(int64(v)).UTC()
	case v >= 1e9:
		return time.Unix(int64(v), 0).UTC()
	default:
		return now.Add(time.Duration(v * float64(time.Second))).UTC()
	}
}

// absoluteTime only accepts an epoch timestamp (used for quota reset times).
func absoluteTime(n flexNumber) time.Time {
	v := float64(n)
	if math.IsNaN(v) || math.IsInf(v, 0) || v <= 0 {
		return time.Time{}
	}
	var t time.Time
	switch {
	case v >= 1e12:
		t = time.UnixMilli(int64(v))
	case v >= 1e9:
		t = time.Unix(int64(v), 0)
	default:
		return time.Time{}
	}
	if t.Before(time.Date(2000, 1, 1, 0, 0, 0, 0, time.UTC)) || t.After(time.Date(2100, 1, 1, 0, 0, 0, 0, time.UTC)) {
		return time.Time{}
	}
	return t.UTC()
}

var _ json.Unmarshaler = (*flexNumber)(nil)
