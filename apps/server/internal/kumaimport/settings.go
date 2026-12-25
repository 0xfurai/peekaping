package kumaimport

import (
	"encoding/json"
	"math"
	"slices"
	"strconv"
	"strings"

	"peekaping/internal/modules/setting"
	"peekaping/internal/modules/workspaceport"
)

// settings maps the data retention period and the certificate expiry days, and adds a note for
// each other setting that is in use, and for the tables of c.data.counts that have rows
func (c *converter) settings() workspaceport.Settings {
	values := c.settingValues()
	about := c.about(workspaceport.RecordSettings, "", "")
	mapped := workspaceport.Settings{
		DataRetentionDays:    retentionDays(about, values["keepDataPeriodDays"]),
		CertExpiryNotifyDays: certDays(about, values["tlsExpiryNotifyDays"]),
	}
	for _, other := range otherSettings {
		if value, stored := values[other.key]; stored {
			if shown, used := other.used(value); used {
				about.dropped(other.key, shown)
			}
		}
	}
	c.noteNotImported()
	return mapped
}

// settingValues are the values of Kuma's setting table by key. Each holds JSON, and one that
// doesn't is read as text, as Kuma reads it.
func (c *converter) settingValues() map[string]any {
	values := map[string]any{}
	for _, r := range c.data.rows("setting") {
		var value any
		if err := json.Unmarshal([]byte(r.text("value")), &value); err != nil {
			value = r.text("value")
		}
		values[r.text("key")] = value
	}
	return values
}

// text writes a setting's value for a note
func text(value any) string {
	switch v := value.(type) {
	case string:
		return v
	case float64:
		return strconv.FormatFloat(v, 'f', -1, 64)
	case bool:
		return strconv.FormatBool(v)
	case []any:
		parts := make([]string, len(v))
		for i, part := range v {
			parts[i] = text(part)
		}
		return strings.Join(parts, ", ")
	}
	return ""
}

// number is a value that Kuma reads as a number, its fraction cut off
func number(value any) (float64, bool) {
	n, err := strconv.ParseFloat(strings.TrimSpace(text(value)), 64)
	return math.Trunc(n), err == nil && !math.IsNaN(n)
}

// retentionDays is Kuma's period, 0 to keep the workspace's own. Kuma deletes nothing for a period
// under 1, and the nearest Peekaping has is its longest.
func retentionDays(about about, value any) int {
	if value == nil {
		return 0
	}
	days, ok := number(value)
	if !ok {
		about.dropped("keepDataPeriodDays", text(value))
		return 0
	}
	if days < setting.MinDataRetentionDays || days > setting.MaxDataRetentionDays {
		about.changed("keepDataPeriodDays", text(value), strconv.Itoa(setting.MaxDataRetentionDays))
		return setting.MaxDataRetentionDays
	}
	return int(days)
}

// certDays are the days before a certificate expires that Kuma notifies at: nil to keep the
// workspace's own, and empty for none
func certDays(about about, value any) []int {
	if value == nil {
		return nil
	}
	list, ok := value.([]any)
	if !ok {
		about.dropped("tlsExpiryNotifyDays", text(value))
		return nil
	}
	days := []int{}
	for _, item := range list {
		if n, ok := number(item); ok && n >= 0 && n <= math.MaxInt32 {
			days = append(days, int(n))
		}
	}
	if len(days) != len(list) {
		kept := make([]any, len(days))
		for i, day := range days {
			kept[i] = float64(day)
		}
		about.changed("tlsExpiryNotifyDays", text(list), text(kept))
	}
	return days
}

// otherSetting is a setting of Kuma's settings pages that Peekaping has no place for. used gives
// the value to note, and false for the default. What Kuma keeps for itself (jwtSecret,
// database_version and the like) isn't listed.
type otherSetting struct {
	key  string
	used func(value any) (string, bool)
}

// truthy is how Kuma reads a switch
func truthy(value any) bool {
	switch v := value.(type) {
	case nil:
		return false
	case bool:
		return v
	case float64:
		return v != 0
	case string:
		return v != "" && v != "false" && v != "0"
	}
	return true
}

// turnedOn is a switch that is off by default, and turnedOff one that is on
func turnedOn(value any) (string, bool)  { return "true", truthy(value) }
func turnedOff(value any) (string, bool) { return "false", value != nil && !truthy(value) }

// changedFrom is a text that is set to something else than nothing and than the default
func changedFrom(standard string) func(any) (string, bool) {
	return func(value any) (string, bool) {
		written := text(value)
		return written, written != "" && written != standard
	}
}

// secretSet is a text that is set, whose value no note may hold
func secretSet(value any) (string, bool) { return "", text(value) != "" }

// ownDomainDays are other days than Kuma's to warn of an expiring domain at
func ownDomainDays(value any) (string, bool) {
	list, ok := value.([]any)
	if !ok {
		return text(value), value != nil
	}
	days := make([]string, len(list))
	for i, day := range list {
		days[i] = text(day)
	}
	slices.Sort(days)
	return text(value), !slices.Equal(days, []string{"14", "21", "7"})
}

var otherSettings = []otherSetting{
	// Peekaping's own server's zone is the one its times are in
	{"serverTimezone", changedFrom("UTC")},
	{"domainExpiryNotifyDays", ownDomainDays},
	{"entryPage", changedFrom("dashboard")},
	{"primaryBaseURL", secretSet}, // a URL can hold credentials
	{"nscd", turnedOff},
	{"chromeExecutable", changedFrom("")},
	{"steamAPIKey", secretSet},
	{"globalpingApiToken", secretSet},
	{"cloudflaredTunnelToken", secretSet},
	{"checkUpdate", turnedOff},
	{"checkBeta", turnedOn},
	{"searchEngineIndex", turnedOn},
	{"trustProxy", turnedOn},
	{"disableAuth", turnedOn},
	{"apiEnabled", turnedOn},
	{"prometheusApiEnabled", turnedOn},
}

// noteNotImported adds one note for each kind of record that stays behind
func (c *converter) noteNotImported() {
	counts := c.data.counts
	// 3.0 keeps the users of 2.x in their old table once it has made each one of its own
	users := counts["better_auth_user"]
	if users == 0 {
		users = counts["user"]
	}
	kinds := []struct {
		name  string
		count int
	}{
		{"user", users},
		// 3.0 runs the API keys of 2.x beside its own
		{"api_key", counts["api_key"] + counts["better_auth_apikey"]},
		{"incident", counts["incident"]},
		{"remote_browser", counts["remote_browser"]},
	}
	for _, kind := range kinds {
		if kind.count > 0 {
			c.note(workspaceport.Change{Kind: NoteNotImported, Record: workspaceport.RecordFile, Reason: kind.name, From: strconv.Itoa(kind.count)})
		}
	}
}
