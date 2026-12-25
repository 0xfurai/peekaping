package kumaimport

import (
	"encoding/json"
	"math"
	"strconv"
	"strings"
)

// kumaChannel is the config of one channel of Kuma, whose keys are the fields of the provider's form,
// and the notes on the channel
type kumaChannel struct {
	values map[string]any
	about  about
}

// channelValues reads the config column. Numbers stay as they are written, so that a long id isn't
// rounded.
func channelValues(config string) (map[string]any, bool) {
	if !json.Valid([]byte(config)) {
		return nil, false
	}
	decoder := json.NewDecoder(strings.NewReader(config))
	decoder.UseNumber()
	var values map[string]any
	err := decoder.Decode(&values)
	return values, err == nil && values != nil
}

// text is a string or a number as a string, and "" for anything else
func (k kumaChannel) text(key string) string {
	switch v := k.values[key].(type) {
	case string:
		return strings.ReplaceAll(v, "\x00", "")
	case json.Number:
		return v.String()
	}
	return ""
}

// trimmed is text without the spaces around it, which an address can't have
func (k kumaChannel) trimmed(key string) string { return strings.TrimSpace(k.text(key)) }

// on is whether Kuma's code, which is JavaScript, takes the value for true
func (k kumaChannel) on(key string) bool {
	switch v := k.values[key].(type) {
	case nil:
		return false
	case bool:
		return v
	case string:
		return v != ""
	case json.Number:
		return k.number(key) != 0
	}
	return true
}

// number is a value as a whole number: 0 for what isn't one or is absurdly large
func (k kumaChannel) number(key string) int {
	f, err := strconv.ParseFloat(strings.TrimSpace(k.text(key)), 64)
	// Written this way round, NaN is refused too
	if err != nil || !(math.Abs(f) <= 1e9) {
		return 0
	}
	return int(f)
}

// within keeps a number in the range Peekaping takes, and notes one that was outside it
func (k kumaChannel) within(key string, n, least, most int) int {
	fitted := min(max(n, least), most)
	if fitted != n {
		k.about.changed(key, strconv.Itoa(n), strconv.Itoa(fitted))
	}
	return fitted
}

// oneOf is the value if it is one Peekaping has, and otherwise fallback, with a note on a value that
// was set
func (k kumaChannel) oneOf(key, fallback string, known ...string) string {
	value := k.text(key)
	for _, one := range known {
		if value == one {
			return value
		}
	}
	if value != "" {
		k.about.changed(key, value, fallback)
	}
	return fallback
}

// drop notes a setting that has no place, if it is set, with its value
func (k kumaChannel) drop(key string) {
	if value := k.text(key); value != "" {
		k.about.dropped(key, value)
	}
}

// dropSecret is drop for a value that can hold a secret
func (k kumaChannel) dropSecret(key string) {
	if k.text(key) != "" {
		k.about.dropped(key, "")
	}
}

// dropOn notes a switch that has no place, if it is on
func (k kumaChannel) dropOn(key string) {
	if k.on(key) {
		k.about.dropped(key, "true")
	}
}
