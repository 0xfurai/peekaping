package kumaimport

import (
	"encoding/json"
	"testing"

	"peekaping/internal/kumaimport/kumaimporttest"
	"peekaping/internal/modules/heartbeat"
	"peekaping/internal/modules/monitor"
	"peekaping/internal/modules/notification_channel/providers"
	"peekaping/internal/modules/workspaceport"

	liquid "github.com/osteele/liquid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// providersWithoutEquivalent are the names of the providers of Kuma 2.5.3 and 3.0 that Peekaping
// has nothing for
var providersWithoutEquivalent = []string{
	"AlertNow", "AliyunSMS", "Bark", "Bitrix24", "Brevo", "CallMeBot", "Cellsynt", "ClickUp", "DingDing", "Elks", "Feishu",
	"FlashDuty", "Flowtriq", "FreeMobile", "GoAlert", "GoogleSheets", "HaloPSA", "HeiiOnCall", "HomeAssistant", "Indigo",
	"JiraServiceManagement", "Keep", "Kook", "MicrosoftGraph", "Milky", "OneBot", "OneChat", "Onesender", "Ooredoo", "OpsiMate",
	"PushByTechulus", "PushDeer", "PushPlus", "Resend", "SIGNL4", "SMSEagle", "SMSGateway", "SMSManager", "SMSPartner",
	"SMSPlanet", "ServerChan", "SevenIO", "Splunk", "SpugPush", "Teltonika", "TurboSMTP", "VK", "VKTeams", "WPush", "Webpush",
	"Whatsapp360messenger", "WxPusher", "YZJ", "ZohoCliq", "alerta", "amootsms", "apprise", "bale", "bearsms", "clicksendsms",
	"egosms", "evolution", "fluxer", "gorush", "gtxmessaging", "lunasea", "max", "nextcloudtalk", "nostr", "notifery",
	"notifyapp", "octopush", "openwa", "pinglet", "plivo", "promosms", "pumble", "pushy", "rocket.chat", "serwersms",
	"signalgrid", "smsc", "smsir", "squadcast", "stackfield", "telnyx", "threema", "trigv", "whapi", "install_email",
}

// AC3 and AC4: a channel of another provider is named, with the monitors that used it
func TestConvert_NamesTheChannelsPeekapingHasNoProviderFor(t *testing.T) {
	eachVersion(t, func(t *testing.T, db *kumaimporttest.DB) {
		web := db.Insert("monitor", httpMonitor("web", nil))
		api := db.Insert("monitor", httpMonitor("api", nil))
		unused := ref(db.Insert("notification", kumaChannelRow("unused", "apprise", map[string]any{"appriseURL": "S3CRET"})))
		refs := map[string]string{}
		for _, provider := range providersWithoutEquivalent {
			id := db.Insert("notification", kumaChannelRow("my "+provider, provider, map[string]any{"token": "S3CRET"}))
			db.Insert("monitor_notification", kumaimporttest.Row{"monitor_id": web, "notification_id": id})
			db.Insert("monitor_notification", kumaimporttest.Row{"monitor_id": api, "notification_id": id})
			refs[provider] = ref(id)
		}

		result := convert(t, db)

		assert.Empty(t, result.Document.NotificationChannels)
		skipped := map[string]workspaceport.Change{}
		for _, note := range notesOf(result, NoteChannelSkippedProvider) {
			skipped[note.Ref] = note
		}
		for _, provider := range providersWithoutEquivalent {
			t.Run(provider, func(t *testing.T) {
				assert.Equal(t, workspaceport.Change{
					Kind: NoteChannelSkippedProvider, Record: workspaceport.RecordNotificationChannel, Ref: refs[provider],
					Name: "my " + provider, Reason: provider, Monitors: []string{"api", "web"},
				}, skipped[refs[provider]])
			})
		}
		assert.Equal(t, "apprise", skipped[unused].Reason)
		assert.Empty(t, skipped[unused].Monitors)
	})
}

func TestConvert_ChannelsThatCantBeRead(t *testing.T) {
	db := kumaimporttest.New(t, "2.5.3")
	web := db.Insert("monitor", httpMonitor("web", nil))
	insert := func(name string, config any) string {
		id := db.Insert("notification", kumaimporttest.Row{"name": name, "config": config, "user_id": 1})
		db.Insert("monitor_notification", kumaimporttest.Row{"monitor_id": web, "notification_id": id})
		return ref(id)
	}
	cases := map[string]struct{ ref, reason string }{
		"NULL":          {insert("NULL", nil), "the config is not a JSON object"},
		"empty":         {insert("empty", ""), "the config is not a JSON object"},
		"text":          {insert("text", `S3CRET`), "the config is not a JSON object"},
		"cut off":       {insert("cut off", `{"type":"slack","slackwebhookURL":"S3CRET`), "the config is not a JSON object"},
		"two objects":   {insert("two objects", `{"type":"slack"}{}`), "the config is not a JSON object"},
		"an array":      {insert("an array", `["S3CRET"]`), "the config is not a JSON object"},
		"null":          {insert("null", `null`), "the config is not a JSON object"},
		"no type":       {insert("no type", `{"slackwebhookURL":"S3CRET"}`), "the config names no provider"},
		"type a number": {insert("type a number", `{"type":5}`), "the config names no provider"},
		"a BLOB":        {insert("a BLOB", []byte{0xff, 0x00}), "the config is not a JSON object"},
	}

	result := convert(t, db)

	assert.Empty(t, result.Document.NotificationChannels)
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			assert.Contains(t, result.Notes, workspaceport.Change{
				Kind: NoteSkippedInvalid, Record: workspaceport.RecordNotificationChannel, Ref: tc.ref,
				Name: name, Reason: tc.reason, Monitors: []string{"web"},
			})
		})
	}
}

// Every value can be of the wrong type, and nothing of it may stop the import
func TestConvert_SurvivesAbsurdChannelValues(t *testing.T) {
	values := []any{nil, true, -1, 1e300, "", "x", []any{1}, map[string]any{"a": 1}}
	db := kumaimporttest.New(t, "2.5.3")
	seen := map[string]bool{}
	for _, tc := range providerCases {
		if seen[tc.provider] {
			continue
		}
		seen[tc.provider] = true
		for _, value := range values {
			config := map[string]any{}
			for _, same := range providerCases {
				if same.provider == tc.provider {
					for key := range same.kuma {
						config[key] = value
					}
				}
			}
			db.Insert("notification", kumaChannelRow("absurd", tc.provider, config))
		}
	}

	convert(t, db)
}

func TestConvert_ChannelNamesAndFlags(t *testing.T) {
	db := kumaimporttest.New(t, "2.5.3")
	line := map[string]any{"type": "line", "lineChannelAccessToken": "S3CRET", "lineUserID": "U1"}
	config, err := json.Marshal(line)
	require.NoError(t, err)
	unnamed := db.Insert("notification", kumaimporttest.Row{"config": string(config), "active": 1, "is_default": 1, "user_id": 1})
	off := db.Insert("notification", kumaimporttest.Row{"name": "off", "config": string(config), "active": 0, "is_default": 0, "user_id": 1})
	nameless := db.Insert("notification", kumaimporttest.Row{"name": "", "config": `{"type":"apprise"}`, "user_id": 1})

	result := convert(t, db)

	channels := map[string]workspaceport.NotificationChannel{}
	for _, channel := range result.Document.NotificationChannels {
		channels[channel.Ref] = channel
	}
	assert.Equal(t, "line", channels[ref(unnamed)].Name)
	assert.True(t, channels[ref(unnamed)].IsDefault)
	assert.True(t, channels[ref(unnamed)].Active)
	assert.False(t, channels[ref(off)].Active)
	assert.False(t, channels[ref(off)].IsDefault)
	assert.Equal(t, []string{}, channels[ref(off)].SensitiveFields)
	assert.Equal(t, []string{NoteNameChanged + " "}, noteLines(result, ref(unnamed)))
	require.Len(t, notesOf(result, NoteChannelSkippedProvider), 1)
	assert.Equal(t, ref(nameless), notesOf(result, NoteChannelSkippedProvider)[0].Ref)
	assert.Equal(t, "apprise", notesOf(result, NoteChannelSkippedProvider)[0].Name)
}

// A channel that could never send in Peekaping is left out, and says which monitors used it
func TestConvert_LeavesOutChannelsThatCouldNotSend(t *testing.T) {
	db := kumaimporttest.New(t, "2.5.3")
	web := db.Insert("monitor", httpMonitor("web", nil))
	insert := func(name, provider string, config map[string]any) string {
		id := db.Insert("notification", kumaChannelRow(name, provider, config))
		db.Insert("monitor_notification", kumaimporttest.Row{"monitor_id": web, "notification_id": id})
		return ref(id)
	}
	cases := map[string]struct{ ref, reason string }{
		"smtp without a login": {
			insert("smtp without a login", "smtp", map[string]any{"smtpHost": "relay", "smtpPort": 25, "smtpFrom": "a@example.com", "smtpTo": "b@example.com"}),
			"Peekaping's SMTP channel needs a username and a password",
		},
		"a WhatsApp group with a dash": {
			insert("a WhatsApp group with a dash", "waha", map[string]any{
				"wahaApiUrl": "http://waha:3000", "wahaSession": "default", "wahaChatId": "49170000-1600000000@g.us", "wahaApiKey": "S3CRET",
			}),
			"Peekaping removes the dashes of a chat id, so it can't send to this WhatsApp chat",
		},
	}
	// The server's own check finds this one, and the core leaves it out
	twilio := insert("twilio from a name", "twilio", map[string]any{
		"twilioAccountSID": "AC1", "twilioAuthToken": "S3CRET", "twilioFromNumber": "Kuma", "twilioToNumber": "+15550002222",
	})

	result := convert(t, db)

	assert.Empty(t, result.Document.NotificationChannels)
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			assert.Contains(t, result.Notes, workspaceport.Change{
				Kind: NoteSkippedInvalid, Record: workspaceport.RecordNotificationChannel, Ref: tc.ref,
				Name: name, Reason: tc.reason, Monitors: []string{"web"},
			})
		})
	}
	invalid := noteLines(result, twilio)
	require.Len(t, invalid, 1)
	assert.Contains(t, invalid[0], NoteSkippedInvalid)
	assert.Contains(t, invalid[0], "FromNumber")
}

// Notes are shown and may be logged, so none holds a secret of the database
func TestConvert_NoChannelNoteHoldsASecret(t *testing.T) {
	db := kumaimporttest.New(t, "2.5.3")
	for _, tc := range providerCases {
		db.Insert("notification", kumaChannelRow(tc.name, tc.provider, tc.kuma))
		// The same config on its own of another provider and without the values a channel needs
		db.Insert("notification", kumaChannelRow(tc.name, "apprise", tc.kuma))
		broken := map[string]any{}
		for key, value := range tc.kuma {
			broken[key] = value
		}
		for _, needed := range []string{"smtpFrom", "telegramChatID", "ntfytopic", "lineUserID", "signalNumber", "twilioAccountSID", "internalRoomId", "wahaSession"} {
			delete(broken, needed)
		}
		broken["smtpFrom"] = "not an address"
		db.Insert("notification", kumaChannelRow(tc.name, tc.provider, broken))
	}

	result := convert(t, db)

	require.NotEmpty(t, notesOf(result, NoteSkippedInvalid))
	notes, err := json.Marshal(result.Notes)
	require.NoError(t, err)
	assert.NotContains(t, string(notes), "S3CRET")
}

// A rewritten template gives in Peekaping what the template gave in Kuma
func TestConvert_TemplatesReadAsInKuma(t *testing.T) {
	db := kumaimporttest.New(t, "2.5.3")
	db.Insert("notification", kumaChannelRow("matrix", "matrix", map[string]any{
		"homeserverUrl": "https://matrix.example.com", "internalRoomId": "!r", "accessToken": "S3CRET", "matrixUseTemplate": true,
		"matrixTemplate": "{{ msg }} | {{ status }} | {{ name }} | {{ heartbeatJSON['status'] }} | {% if monitorJSON %}m{% else %}none{% endif %}",
	}))
	channels := convert(t, db).Document.NotificationChannels
	require.Len(t, channels, 1)
	var config struct {
		Template string `json:"custom_message"`
	}
	require.NoError(t, json.Unmarshal(channels[0].Config, &config))
	render := func(m *monitor.Model, hb *heartbeat.Model, message string) string {
		out, err := liquid.NewEngine().ParseAndRenderString(config.Template, providers.PrepareTemplateBindings(m, hb, message))
		require.NoError(t, err)
		return out
	}
	web := &monitor.Model{Name: "web"}

	assert.Equal(t, "[web] [🔴 Down] timeout | 🔴 Down | web | 0 | m", render(web, &heartbeat.Model{Status: 0}, "timeout"))
	assert.Equal(t, "[web] [✅ Up] 200 - OK | ✅ Up | web | 1 | m", render(web, &heartbeat.Model{Status: 1}, "200 - OK"))
	assert.Equal(t, "My Alert Testing | ⚠️ Test |  |  | none", render(nil, nil, "My Alert Testing"))
}
