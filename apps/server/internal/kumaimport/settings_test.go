package kumaimport

import (
	"testing"

	"peekaping/internal/kumaimport/kumaimporttest"
	"peekaping/internal/modules/workspaceport"

	"github.com/stretchr/testify/assert"
)

// plainSettings are what an install holds once somebody has logged in and saved the settings pages
// without changing anything, and what Kuma keeps for itself
var plainSettings = map[string]string{
	"keepDataPeriodDays": `180`, "tlsExpiryNotifyDays": `[7,14,21]`, "domainExpiryNotifyDays": `[7,14,21]`,
	"serverTimezone": `"UTC"`, "entryPage": `"dashboard"`, "nscd": `true`, "checkUpdate": `true`, "checkBeta": `false`,
	"searchEngineIndex": `false`, "trustProxy": `false`, "disableAuth": `false`, "primaryBaseURL": `""`, "steamAPIKey": `""`,
	"chromeExecutable": `""`, "globalpingApiToken": `""`, "apiEnabled": `false`, "prometheusApiEnabled": `false`,
	"initServerTimezone": `true`, "jwtSecret": `"hunter2pass"`, "migrateAggregateTableState": `"migrated"`,
	"apiKeysEnabled": `true`, "databasePatchedFiles": `{}`,
}

func TestConvert_PlainSettings(t *testing.T) {
	eachVersion(t, func(t *testing.T, db *kumaimporttest.DB) {
		for key, value := range plainSettings {
			db.Insert("setting", settingRow(key, value))
		}

		result := convert(t, db)

		assert.Equal(t, workspaceport.Settings{DataRetentionDays: 180, CertExpiryNotifyDays: []int{7, 14, 21}}, result.Document.Settings)
		assert.Empty(t, result.Notes)
	})
}

// An install that stores none leaves the workspace's own
func TestConvert_NoSettings(t *testing.T) {
	result := convert(t, kumaimporttest.New(t, "2.5.3"))

	assert.Equal(t, workspaceport.Settings{}, result.Document.Settings)
	assert.Empty(t, result.Notes)
}

func TestConvert_RetentionAndCertificateDays(t *testing.T) {
	note := func(kind, reason, from, to string) []workspaceport.Change {
		return []workspaceport.Change{{Kind: kind, Record: workspaceport.RecordSettings, Reason: reason, From: from, To: to}}
	}
	none := []workspaceport.Change{}
	cases := map[string]struct {
		key, value string
		want       workspaceport.Settings
		notes      []workspaceport.Change
	}{
		// clear-old-data.js deletes nothing for a period under 1
		"forever":          {"keepDataPeriodDays", `0`, workspaceport.Settings{DataRetentionDays: 36500}, note(NoteValueChanged, "keepDataPeriodDays", "0", "36500")},
		"below zero":       {"keepDataPeriodDays", `-1`, workspaceport.Settings{DataRetentionDays: 36500}, note(NoteValueChanged, "keepDataPeriodDays", "-1", "36500")},
		"too long":         {"keepDataPeriodDays", `50000`, workspaceport.Settings{DataRetentionDays: 36500}, note(NoteValueChanged, "keepDataPeriodDays", "50000", "36500")},
		"text":             {"keepDataPeriodDays", `"30"`, workspaceport.Settings{DataRetentionDays: 30}, none},
		"not a number":     {"keepDataPeriodDays", `"long"`, workspaceport.Settings{}, note(NoteSettingDropped, "keepDataPeriodDays", "long", "")},
		"null":             {"keepDataPeriodDays", `null`, workspaceport.Settings{}, none},
		"no warnings":      {"tlsExpiryNotifyDays", `[]`, workspaceport.Settings{CertExpiryNotifyDays: []int{}}, none},
		"own days":         {"tlsExpiryNotifyDays", `[30,"3"]`, workspaceport.Settings{CertExpiryNotifyDays: []int{30, 3}}, none},
		"a day below zero": {"tlsExpiryNotifyDays", `[30,-1]`, workspaceport.Settings{CertExpiryNotifyDays: []int{30}}, note(NoteValueChanged, "tlsExpiryNotifyDays", "30, -1", "30")},
		"not a list":       {"tlsExpiryNotifyDays", `14`, workspaceport.Settings{}, note(NoteSettingDropped, "tlsExpiryNotifyDays", "14", "")},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			db := kumaimporttest.New(t, "2.5.3")
			db.Insert("setting", settingRow(tc.key, tc.value))

			result := convert(t, db)

			assert.Equal(t, tc.want, result.Document.Settings)
			assert.Equal(t, tc.notes, notesAbout(result, workspaceport.RecordSettings))
		})
	}
}

// Each setting Peekaping doesn't have, away from its default, and none of the value of a secret
func TestConvert_OtherSettings(t *testing.T) {
	cases := []struct{ key, value, want string }{
		{"serverTimezone", `"Europe/Berlin"`, "Europe/Berlin"},
		{"domainExpiryNotifyDays", `[30]`, "30"},
		{"entryPage", `"statusPage-public"`, "statusPage-public"},
		{"nscd", `false`, "false"},
		{"checkUpdate", `false`, "false"},
		{"checkBeta", `true`, "true"},
		{"searchEngineIndex", `true`, "true"},
		{"trustProxy", `true`, "true"},
		{"disableAuth", `true`, "true"},
		{"apiEnabled", `true`, "true"},
		{"prometheusApiEnabled", `true`, "true"},
		{"chromeExecutable", `"/usr/bin/chromium"`, "/usr/bin/chromium"},
		{"primaryBaseURL", `"https://u:hunter2pass@kuma.example.com"`, ""},
		{"steamAPIKey", `"hunter2pass"`, ""},
		{"globalpingApiToken", `"hunter2pass"`, ""},
		{"cloudflaredTunnelToken", `"hunter2pass"`, ""},
	}
	for _, tc := range cases {
		t.Run(tc.key, func(t *testing.T) {
			db := kumaimporttest.New(t, "2.5.3")
			db.Insert("setting", settingRow(tc.key, tc.value))

			result := convert(t, db)

			assert.Equal(t, []workspaceport.Change{{
				Kind: NoteSettingDropped, Record: workspaceport.RecordSettings, Reason: tc.key, From: tc.want,
			}}, result.Notes)
			assertNoSecrets(t, result, "hunter2pass")
		})
	}
}

// What stays behind is counted: one note a kind, and the two places 3.0 keeps users and API keys
// make one each
func TestConvert_CountsWhatStaysBehind(t *testing.T) {
	left := func(kind, count string) workspaceport.Change {
		return workspaceport.Change{Kind: NoteNotImported, Record: workspaceport.RecordFile, Reason: kind, From: count}
	}
	t.Run("2.5.3", func(t *testing.T) {
		db := kumaimporttest.New(t, "2.5.3")
		db.Exec(`INSERT INTO user (username) VALUES ('a')`)
		db.Exec(`INSERT INTO api_key (key, name, user_id) VALUES ('k', 'one', 1), ('l', 'two', 1)`)
		// one of no page, and one of a page that isn't there
		db.Exec(`INSERT INTO incident (title, content, status_page_id) VALUES ('t', 'c', NULL), ('u', 'c', 7)`)
		db.Exec(`INSERT INTO remote_browser (name, url) VALUES ('b', 'ws://b')`)

		result := convert(t, db)

		assert.Equal(t, []workspaceport.Change{left("user", "1"), left("api_key", "2"), left("incident", "2"), left("remote_browser", "1")}, result.Notes)
	})
	t.Run("3.0.0-beta.1", func(t *testing.T) {
		db := kumaimporttest.New(t, "3.0.0-beta.1")
		// the user of 2.x stays in its old table once 3.0 has made it one of its own
		db.Exec(`INSERT INTO user (username) VALUES ('a')`)
		db.Exec(`INSERT INTO better_auth_user (id, name, email, emailVerified, createdAt, updatedAt)
			VALUES ('1', 'a', 'a@x', 0, 0, 0), ('2', 'b', 'b@x', 0, 0, 0)`)
		db.Exec(`INSERT INTO api_key (key, name) VALUES ('k', 'one')`)
		db.Exec(`INSERT INTO better_auth_apikey (id, key, referenceId, createdAt, updatedAt) VALUES ('1', 'l', '1', 0, 0)`)

		result := convert(t, db)

		assert.Equal(t, []workspaceport.Change{left("user", "2"), left("api_key", "2")}, result.Notes)
	})
}
