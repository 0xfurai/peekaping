package kumaimport

import (
	"encoding/json"
	"fmt"
	"testing"

	"peekaping/internal/kumaimport/kumaimporttest"
	"peekaping/internal/modules/workspaceport"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// What Kuma's {{ status }} and {{ msg }} give, written in what Peekaping's templates have
const (
	kumaStatus  = `{% if status == 'UP' %}✅ Up{% elsif status == 'DOWN' %}🔴 Down{% else %}⚠️ Test{% endif %}`
	kumaMessage = `{% if status == 'UP' %}[{{ name }}] [✅ Up] {% elsif status == 'DOWN' %}[{{ name }}] [🔴 Down] {% endif %}{{ msg }}`
)

// kumaChannelRow is a row of Kuma's notification table, as Kuma saves it: the config repeats the
// name, the type and the flags
func kumaChannelRow(name, provider string, config map[string]any) kumaimporttest.Row {
	saved := map[string]any{"name": name, "type": provider, "isDefault": false, "applyExisting": false}
	for key, value := range config {
		saved[key] = value
	}
	text, err := json.Marshal(saved)
	if err != nil {
		panic(err)
	}
	return kumaimporttest.Row{"name": name, "config": string(text), "active": 1, "user_id": 1}
}

// noteLines are the notes on the channel with the ref, each as one line
func noteLines(result *Result, ref string) []string {
	lines := []string{}
	for _, n := range result.Notes {
		if n.Record != workspaceport.RecordNotificationChannel || n.Ref != ref {
			continue
		}
		switch n.Kind {
		case NoteSettingDropped:
			lines = append(lines, fmt.Sprintf("dropped %s=%s", n.Reason, n.From))
		case NoteValueChanged:
			lines = append(lines, fmt.Sprintf("changed %s %s -> %s", n.Reason, n.From, n.To))
		default:
			lines = append(lines, n.Kind+" "+n.Reason)
		}
	}
	return lines
}

type providerCase struct {
	name     string
	provider string
	kuma     map[string]any
	wantType string
	want     map[string]any
	notes    []string
}

var providerCases = []providerCase{
	{
		name: "smtp with everything", provider: "smtp", wantType: "smtp",
		kuma: map[string]any{
			"smtpHost": "smtp.example.com", "smtpPort": 465, "smtpSecure": true, "smtpIgnoreTLSError": true, "smtpIgnoreSTARTTLS": false,
			"smtpUsername": "mailer", "smtpPassword": "S3CRET-smtp", "smtpFrom": `"Uptime Kuma" <kuma@example.com>`,
			"smtpTo": "ops@example.com, dev@example.com", "smtpCC": "cc@corp.example", "smtpBCC": "bcc@corp.example",
			"customSubject": " {{ name }}: {{ msg }} ", "customBody": "<b>{{ msg }}</b>", "htmlBody": true,
			"smtpAdditionalHeaders": `{"X-Token":"S3CRET-header"}`, "smtpDkimDomain": "example.com", "smtpDkimKeySelector": "2017",
			"smtpDkimPrivateKey": "S3CRET-dkim", "smtpDkimHashAlgo": "sha256", "smtpDkimheaderFieldNames": "message-id:date",
			"smtpDkimskipFields": "date",
		},
		want: map[string]any{
			"smtp_host": "smtp.example.com", "smtp_port": 465, "smtp_secure": true, "username": "mailer", "password": "S3CRET-smtp",
			"from": "kuma@example.com", "to": "ops@example.com, dev@example.com", "cc": "cc@corp.example", "bcc": "bcc@corp.example",
			"custom_subject": "{{ name }}: {% if status == 'UP' %}[{{ name }}] [✅ Up] {% elsif status == 'DOWN' %}[{{ name }}] [🔴 Down] {% endif %}{{ msg | strip_newlines }}",
			"custom_body":    "<b>" + kumaMessage + "</b>",
		},
		notes: []string{
			`changed smtpFrom "Uptime Kuma" <kuma@example.com> -> kuma@example.com`,
			"dropped smtpIgnoreTLSError=true", "dropped htmlBody=true", "dropped smtpAdditionalHeaders=",
			"dropped smtpDkimDomain=example.com", "dropped smtpDkimKeySelector=2017", "dropped smtpDkimPrivateKey=",
			"dropped smtpDkimHashAlgo=sha256", "dropped smtpDkimheaderFieldNames=message-id:date", "dropped smtpDkimskipFields=date",
		},
	},
	{
		name: "smtp with only a CC, no port and STARTTLS off", provider: "smtp", wantType: "smtp",
		kuma: map[string]any{
			"smtpHost": "relay.example.com", "smtpSecure": false, "smtpIgnoreSTARTTLS": true, "smtpUsername": "mailer",
			"smtpPassword": "S3CRET-smtp", "smtpFrom": "kuma@example.com", "smtpCC": "cc@corp.example",
			// Kept from another type of subject, and without a DKIM domain Kuma signs nothing
			"smtpDkimKeySelector": "2017",
		},
		want: map[string]any{
			"smtp_host": "relay.example.com", "smtp_port": 587, "smtp_secure": false, "username": "mailer", "password": "S3CRET-smtp",
			"from": "kuma@example.com", "to": "cc@corp.example", "cc": "", "bcc": "", "custom_subject": "", "custom_body": kumaMessage,
		},
		notes: []string{"changed smtpTo  -> cc@corp.example", "dropped smtpIgnoreSTARTTLS=true"},
	},
	{
		name: "smtp with only a BCC", provider: "smtp", wantType: "smtp",
		kuma: map[string]any{
			"smtpHost": "smtp.example.com", "smtpPort": "25", "smtpUsername": "mailer", "smtpPassword": "S3CRET-smtp",
			"smtpFrom": "kuma@example.com", "smtpBCC": "hidden@corp.example", "customBody": "{{ hostnameOrURL }} S3CRET-template",
		},
		want: map[string]any{
			"smtp_host": "smtp.example.com", "smtp_port": 25, "smtp_secure": false, "username": "mailer", "password": "S3CRET-smtp",
			"from": "kuma@example.com", "to": "kuma@example.com", "cc": "", "bcc": "hidden@corp.example", "custom_subject": "", "custom_body": kumaMessage,
		},
		notes: []string{"changed smtpTo  -> kuma@example.com", "dropped customBody="},
	},
	{
		name: "telegram with everything", provider: "telegram", wantType: "telegram",
		kuma: map[string]any{
			"telegramBotToken": "S3CRET-bot", "telegramChatID": "-100123", "telegramMessageThreadID": "42",
			"telegramServerUrl": "https://tg.example.com", "telegramUseTemplate": true, "telegramTemplateParseMode": "HTML",
			"telegramTemplate": "<b>{{ monitorJSON['name'] }}</b> {{status}}\n{{ msg }}", "telegramSendSilently": true, "telegramProtectContent": true,
		},
		want: map[string]any{
			"bot_token": "S3CRET-bot", "chat_id": "-100123", "message_thread_id": "42", "server_url": "https://tg.example.com",
			"use_template": true, "template_parse_mode": "HTML", "template": "<b>{{ name }}</b> " + kumaStatus + "\n" + kumaMessage,
			"send_silently": true, "protect_content": true,
		},
	},
	{
		name: "telegram MarkdownV2 template", provider: "telegram", wantType: "telegram",
		kuma: map[string]any{
			"telegramBotToken": "S3CRET-bot", "telegramChatID": 123, "telegramUseTemplate": true,
			"telegramTemplateParseMode": "MarkdownV2", "telegramTemplate": "*{{ name }}*",
		},
		want: map[string]any{
			"bot_token": "S3CRET-bot", "chat_id": "123", "message_thread_id": "", "server_url": "https://api.telegram.org",
			"use_template": true, "template_parse_mode": "plain", "template": kumaMessage, "send_silently": false, "protect_content": false,
		},
		notes: []string{"dropped telegramTemplate="},
	},
	{
		name: "webhook with a custom body", provider: "webhook", wantType: "webhook",
		kuma: map[string]any{
			"webhookURL": "https://hooks.example.com/x?token=S3CRET-query", "webhookContentType": "custom", "httpMethod": "post",
			"webhookCustomBody":        `{"text":"{{ msg }}"{% if monitorJSON %},"name":"{{ monitorJSON.name }}"{% else %}{% endif %}}`,
			"webhookAdditionalHeaders": `{ "Authorization": "S3CRET-auth" }`,
		},
		want: map[string]any{
			"webhook_url": "https://hooks.example.com/x?token=S3CRET-query", "webhook_content_type": "custom",
			"webhook_custom_body":        `{"text":"` + kumaMessage + `"{% if monitor %},"name":"{{ name }}"{% else %}{% endif %}}`,
			"webhook_additional_headers": `{"Authorization":"S3CRET-auth","Content-Type":"application/x-www-form-urlencoded"}`,
			"webhook_signing_secret":     "",
		},
	},
	{
		name: "webhook with a custom body and its content type", provider: "webhook", wantType: "webhook",
		kuma: map[string]any{
			"webhookURL": "https://hooks.example.com/x", "webhookContentType": "custom", "webhookCustomBody": "down",
			"webhookAdditionalHeaders": `{"content-type": "application/json"}`,
		},
		want: map[string]any{
			"webhook_url": "https://hooks.example.com/x", "webhook_content_type": "custom", "webhook_custom_body": "down",
			"webhook_additional_headers": `{"content-type": "application/json"}`, "webhook_signing_secret": "",
		},
	},
	{
		name: "webhook with a template of other variables", provider: "webhook", wantType: "webhook",
		kuma: map[string]any{
			"webhookURL": "https://hooks.example.com/x", "webhookContentType": "custom",
			"webhookCustomBody": `{"key":"S3CRET-body","ping":{{ heartbeatJSON['ping'] }}}`,
		},
		want: map[string]any{
			"webhook_url": "https://hooks.example.com/x", "webhook_content_type": "json", "webhook_custom_body": "",
			"webhook_additional_headers": "", "webhook_signing_secret": "",
		},
		notes: []string{"dropped webhookCustomBody="},
	},
	{
		name: "webhook with GET", provider: "webhook", wantType: "webhook",
		kuma: map[string]any{"webhookURL": "https://hooks.example.com/x", "webhookContentType": "json", "httpMethod": "get"},
		want: map[string]any{
			"webhook_url": "https://hooks.example.com/x", "webhook_content_type": "json", "webhook_custom_body": "",
			"webhook_additional_headers": "", "webhook_signing_secret": "",
		},
		notes: []string{"dropped httpMethod=get", "changed payload Uptime Kuma -> Peekaping"},
	},
	{
		name: "webhook with form data", provider: "webhook", wantType: "webhook",
		kuma: map[string]any{"webhookURL": "https://hooks.example.com/x", "webhookContentType": "form-data", "webhookCustomBody": "stale"},
		want: map[string]any{
			"webhook_url": "https://hooks.example.com/x", "webhook_content_type": "form-data", "webhook_custom_body": "",
			"webhook_additional_headers": "", "webhook_signing_secret": "",
		},
		notes: []string{"changed payload Uptime Kuma -> Peekaping"},
	},
	{
		name: "slack rich", provider: "slack", wantType: "slack",
		kuma: map[string]any{
			"slackwebhookURL": "https://hooks.slack.com/services/S3CRET", "slackusername": "kuma", "slackiconemo": ":robot:",
			"slackchannel": "#ops", "slackrichmessage": true, "slackIncludeGroupName": false, "slackchannelnotify": true,
		},
		want: map[string]any{
			"slack_webhook_url": "https://hooks.slack.com/services/S3CRET", "slack_bot_token": "", "slack_username": "kuma",
			"slack_icon_emoji": ":robot:", "slack_channel": "#ops", "slack_rich_message": true, "slack_channel_notify": true,
		},
	},
	{
		// A plain message names the monitor only through a template
		name: "slack plain", provider: "slack", wantType: "slack",
		kuma: map[string]any{"slackwebhookURL": "https://hooks.slack.com/services/S3CRET", "slackrichmessage": false},
		want: map[string]any{
			"slack_webhook_url": "https://hooks.slack.com/services/S3CRET", "slack_bot_token": "", "slack_username": "",
			"slack_icon_emoji": "", "slack_channel": "", "slack_rich_message": false, "slack_channel_notify": false,
			"use_template": true, "template": kumaMessage,
		},
	},
	{
		// Kuma sends a template's text alone, without the blocks
		name: "slack template", provider: "slack", wantType: "slack",
		kuma: map[string]any{
			"slackwebhookURL": "https://hooks.slack.com/services/S3CRET", "slackrichmessage": true,
			"slackUseTemplate": true, "slackTemplate": "{{ NAME }} {{ STATUS }}",
		},
		want: map[string]any{
			"slack_webhook_url": "https://hooks.slack.com/services/S3CRET", "slack_bot_token": "", "slack_username": "",
			"slack_icon_emoji": "", "slack_channel": "", "slack_rich_message": false, "slack_channel_notify": false,
			"use_template": true, "template": "{{ name }} " + kumaStatus,
		},
	},
	{
		name: "ntfy with everything", provider: "ntfy", wantType: "ntfy",
		kuma: map[string]any{
			"ntfytopic": "alerts", "ntfyserverurl": "https://ntfy.example.com/", "ntfyPriority": 3, "ntfyPriorityDown": 5,
			"ntfyAuthenticationMethod": "usernamePassword", "ntfyusername": "kuma", "ntfypassword": "S3CRET-ntfy",
			"ntfyIcon": "https://example.com/i.png?k=S3CRET-icon", "ntfyCall": "yes", "ntfyUseTemplate": true,
			"ntfyCustomTitle": "{{ name }}\n{{ status }}", "ntfyCustomMessage": "{{ hostnameOrURL }} S3CRET-template",
		},
		want: map[string]any{
			"server_url": "https://ntfy.example.com/", "topic": "alerts", "authentication_type": "basic", "username": "kuma",
			"password": "S3CRET-ntfy", "token": "", "priority": 5, "tags": "", "title": "{{ name }} " + kumaStatus,
			"custom_message": "", "ignore_tls_errors": false,
		},
		notes: []string{"changed ntfyPriority 3 -> 5", "dropped ntfyCustomMessage=", "dropped ntfyIcon=", "dropped ntfyCall=yes"},
	},
	{
		name: "ntfy with a token, on ntfy.sh", provider: "ntfy", wantType: "ntfy",
		kuma: map[string]any{
			"ntfytopic": "alerts", "ntfyPriority": 5, "ntfyAuthenticationMethod": "accessToken", "ntfyaccesstoken": "S3CRET-token",
			// Not used, since the template is off
			"ntfyUseTemplate": false, "ntfyCustomTitle": "{{ name }}",
		},
		want: map[string]any{
			"server_url": "https://ntfy.sh", "topic": "alerts", "authentication_type": "token", "username": "", "password": "",
			"token": "S3CRET-token", "priority": 5, "tags": "", "title": "Peekaping Alert - {{ name }}", "custom_message": "",
			"ignore_tls_errors": false,
		},
	},
	{
		// Kuma sends Down one above the priority when it has none of its own
		name: "ntfy without a password or a Down priority", provider: "ntfy", wantType: "ntfy",
		kuma: map[string]any{"ntfytopic": "alerts", "ntfyPriority": 2, "ntfyAuthenticationMethod": "usernamePassword", "ntfyusername": "kuma"},
		want: map[string]any{
			"server_url": "https://ntfy.sh", "topic": "alerts", "authentication_type": "none", "username": "", "password": "",
			"token": "", "priority": 3, "tags": "", "title": "Peekaping Alert - {{ name }}", "custom_message": "", "ignore_tls_errors": false,
		},
		notes: []string{"changed ntfyAuthenticationMethod usernamePassword -> none", "changed ntfyPriority 2 -> 3"},
	},
	{
		name: "pagerduty", provider: "PagerDuty", wantType: "pagerduty",
		kuma: map[string]any{"pagerdutyIntegrationKey": "S3CRET-pd", "pagerdutyPriority": "critical", "pagerdutyAutoResolve": "resolve"},
		want: map[string]any{
			"pagerduty_integration_key": "S3CRET-pd", "pagerduty_integration_url": "https://events.pagerduty.com/v2/enqueue",
			"pagerduty_priority": "critical", "pagerduty_auto_resolve": "resolve",
		},
	},
	{
		name: "pagerduty with defaults", provider: "PagerDuty", wantType: "pagerduty",
		kuma: map[string]any{"pagerdutyIntegrationKey": "S3CRET-pd", "pagerdutyIntegrationUrl": "https://events.eu.pagerduty.com/v2/enqueue"},
		want: map[string]any{
			"pagerduty_integration_key": "S3CRET-pd", "pagerduty_integration_url": "https://events.eu.pagerduty.com/v2/enqueue",
			"pagerduty_priority": "warning", "pagerduty_auto_resolve": "0",
		},
	},
	{
		name: "opsgenie", provider: "Opsgenie", wantType: "opsgenie",
		kuma: map[string]any{"opsgenieRegion": "eu", "opsgenieApiKey": "S3CRET-og", "opsgeniePriority": 1},
		want: map[string]any{"region": "eu", "api_key": "S3CRET-og", "priority": 1},
	},
	{
		name: "opsgenie with defaults", provider: "Opsgenie", wantType: "opsgenie",
		kuma: map[string]any{"opsgenieApiKey": "S3CRET-og"},
		want: map[string]any{"region": "us", "api_key": "S3CRET-og", "priority": 3},
	},
	{
		name: "google chat", provider: "GoogleChat", wantType: "google_chat",
		kuma: map[string]any{
			"googleChatWebhookURL": "https://chat.googleapis.com/v1/spaces/A/messages?key=S3CRET", "googleChatMaxRetries": 5,
			"googleChatUseTemplate": true, "googleChatTemplate": "S3CRET-template {{ msg }}",
		},
		want:  map[string]any{"webhook_url": "https://chat.googleapis.com/v1/spaces/A/messages?key=S3CRET"},
		notes: []string{"dropped googleChatTemplate=", "dropped googleChatMaxRetries=5"},
	},
	{
		name: "grafana oncall", provider: "GrafanaOncall", wantType: "grafana_oncall",
		kuma: map[string]any{"GrafanaOncallURL": "https://oncall.example.com/integrations/v1/webhook/S3CRET/"},
		want: map[string]any{"grafana_oncall_url": "https://oncall.example.com/integrations/v1/webhook/S3CRET/"},
	},
	{
		name: "signal", provider: "signal", wantType: "signal",
		kuma: map[string]any{
			"signalURL": "http://signal:8080/v2/send", "signalNumber": "+15550001", "signalRecipients": "+15550002, +15550003",
			"signalUseTemplate": true, "signalTemplate": `{{ name }} {{ heartbeatJSON["status"] }} {% if heartbeatJSON %}{{ heartbeatJSON.msg }}{% endif %}`,
		},
		want: map[string]any{
			"signal_url": "http://signal:8080/v2/send", "signal_number": "+15550001", "signal_recipients": "+15550002, +15550003",
			"custom_message": "{{ name }} {{ heartbeat.status }} {% if heartbeat %}{{ msg }}{% endif %}",
		},
	},
	{
		// A priority of 0 is 8 to Kuma
		name: "gotify", provider: "gotify", wantType: "gotify",
		kuma: map[string]any{"gotifyapplicationToken": "S3CRET-gotify", "gotifyserverurl": "https://gotify.example.com/", "gotifyPriority": 0},
		want: map[string]any{
			"server_url": "https://gotify.example.com/", "application_token": "S3CRET-gotify", "priority": 8, "title": "", "custom_message": kumaMessage,
		},
	},
	{
		name: "gotify with a priority out of range", provider: "gotify", wantType: "gotify",
		kuma: map[string]any{"gotifyapplicationToken": "S3CRET-gotify", "gotifyserverurl": "https://gotify.example.com", "gotifyPriority": 12},
		want: map[string]any{
			"server_url": "https://gotify.example.com", "application_token": "S3CRET-gotify", "priority": 10, "title": "", "custom_message": kumaMessage,
		},
		notes: []string{"changed gotifyPriority 12 -> 10"},
	},
	{
		name: "pushover", provider: "pushover", wantType: "pushover",
		kuma: map[string]any{
			"pushoveruserkey": "S3CRET-user", "pushoverapptoken": "S3CRET-app", "pushoverdevice": "phone", "pushovertitle": "Alerts",
			"pushoverpriority": "-1", "pushoversounds": "siren", "pushoversounds_up": "magic", "pushoverttl": 3600,
		},
		want: map[string]any{
			"pushover_user_key": "S3CRET-user", "pushover_app_token": "S3CRET-app", "pushover_device": "phone", "pushover_title": "Alerts",
			"pushover_priority": -1, "pushover_sounds": "siren", "pushover_sounds_up": "magic", "pushover_ttl": 3600,
		},
	},
	{
		name: "mattermost", provider: "mattermost", wantType: "mattermost",
		kuma: map[string]any{
			"mattermostWebhookUrl": "https://mm.example.com/hooks/S3CRET", "mattermostusername": "bot",
			"mattermosticonurl": "https://example.com/i.png", "mattermosticonemo": ":a: :b:", "mattermostchannel": "ops",
		},
		want: map[string]any{
			"webhook_url": "https://mm.example.com/hooks/S3CRET", "username": "bot", "channel": "ops",
			"icon_url": "https://example.com/i.png", "icon_emoji": ":a: :b:", "use_template": false, "template": "",
		},
	},
	{
		name: "mattermost with an icon that is no URL", provider: "mattermost", wantType: "mattermost",
		kuma: map[string]any{"mattermostWebhookUrl": "https://mm.example.com/hooks/S3CRET", "mattermosticonurl": "icon.png"},
		want: map[string]any{
			"webhook_url": "https://mm.example.com/hooks/S3CRET", "username": "", "channel": "",
			"icon_url": "", "icon_emoji": "", "use_template": false, "template": "",
		},
		notes: []string{"dropped mattermosticonurl="},
	},
	{
		name: "matrix", provider: "matrix", wantType: "matrix",
		kuma: map[string]any{
			"homeserverUrl": "https://matrix.example.com", "internalRoomId": "!room:example.com", "accessToken": "S3CRET-matrix",
			"matrixUseTemplate": true, "matrixTemplate": "{{ msg }}",
		},
		want: map[string]any{
			"homeserver_url": "https://matrix.example.com", "internal_room_id": "!room:example.com", "access_token": "S3CRET-matrix",
			"custom_message": kumaMessage,
		},
	},
	{
		name: "discord to a thread", provider: "discord", wantType: "discord",
		kuma: map[string]any{
			"discordWebhookUrl": "https://discord.com/api/webhooks/1/S3CRET", "discordUsername": "kuma", "discordPrefixMessage": "@here",
			"discordMessageFormat": "normal", "discordChannelType": "postToThread", "threadId": "1177566663751782411",
			"disableUrl": true, "discordSuppressNotifications": true,
		},
		want: map[string]any{
			"webhook_url": "https://discord.com/api/webhooks/1/S3CRET", "bot_display_name": "kuma", "custom_message_prefix": "@here",
			"message_type": "send_to_thread", "thread_name": "", "thread_id": "1177566663751782411",
		},
		notes: []string{"dropped discordSuppressNotifications=true"},
	},
	{
		// Kuma sends no prefix with a template of its own
		name: "discord template in a new forum post", provider: "discord", wantType: "discord",
		kuma: map[string]any{
			"discordWebhookUrl": "https://discord.com/api/webhooks/1/S3CRET", "discordPrefixMessage": "@here",
			"discordUseMessageTemplate": true, "discordMessageTemplate": "S3CRET-template",
			"discordChannelType": "createNewForumPost", "postName": "Outages",
		},
		want: map[string]any{
			"webhook_url": "https://discord.com/api/webhooks/1/S3CRET", "bot_display_name": "Peekaping", "custom_message_prefix": "",
			"message_type": "send_to_new_forum_post", "thread_name": "Outages", "thread_id": "",
		},
		notes: []string{"dropped discordMessageTemplate="},
	},
	{
		name: "discord minimalist", provider: "discord", wantType: "discord",
		kuma: map[string]any{"discordWebhookUrl": "https://discord.com/api/webhooks/1/S3CRET", "discordMessageFormat": "minimalist"},
		want: map[string]any{
			"webhook_url": "https://discord.com/api/webhooks/1/S3CRET", "bot_display_name": "Peekaping", "custom_message_prefix": "",
			"message_type": "send_to_channel", "thread_name": "", "thread_id": "",
		},
		notes: []string{"dropped discordMessageFormat=minimalist"},
	},
	{
		name: "wecom", provider: "WeCom", wantType: "wecom",
		kuma:  map[string]any{"weComBotKey": "S3CRET-wecom", "weComMentionedMobileList": "13800001111,@all"},
		want:  map[string]any{"webhook_url": "https://qyapi.weixin.qq.com/cgi-bin/webhook/send?key=S3CRET-wecom", "custom_message": ""},
		notes: []string{"dropped weComMentionedMobileList=13800001111,@all"},
	},
	{
		name: "sendgrid", provider: "SendGrid", wantType: "sendgrid",
		kuma: map[string]any{
			"sendgridApiKey": "S3CRET-sg", "sendgridFromEmail": " from@example.com ", "sendgridToEmail": "to@example.com",
			"sendgridCcEmail": "a@example.com,b@example.com", "sendgridBccEmail": "c@example.com", "sendgridSubject": "Outage",
		},
		want: map[string]any{
			"api_key": "S3CRET-sg", "from_email": "from@example.com", "to_email": "to@example.com",
			"cc_email": "a@example.com,b@example.com", "bcc_email": "c@example.com", "subject": "Outage",
		},
	},
	{
		name: "sendgrid with Kuma's subject", provider: "SendGrid", wantType: "sendgrid",
		kuma: map[string]any{
			"sendgridApiKey": "S3CRET-sg", "sendgridFromEmail": "from@example.com", "sendgridToEmail": "to@example.com",
			"sendgridSubject": "Notification from Your Uptime Kuma",
		},
		want: map[string]any{
			"api_key": "S3CRET-sg", "from_email": "from@example.com", "to_email": "to@example.com",
			"cc_email": "", "bcc_email": "", "subject": "{{ name }} - {{ status }}",
		},
	},
	{
		name: "twilio", provider: "twilio", wantType: "twilio",
		kuma: map[string]any{
			"twilioAccountSID": "AC123", "twilioApiKey": "S3CRET-key", "twilioAuthToken": "S3CRET-auth", "twilioMessagingServiceSID": "MG1",
			"twilioFromNumber": "+1 (555) 000-1111", "twilioToNumber": "+15550002222",
		},
		want: map[string]any{
			"twilio_account_sid": "AC123", "twilio_api_key": "S3CRET-key", "twilio_auth_token": "S3CRET-auth",
			"twilio_from_number": "+15550001111", "twilio_to_number": "+15550002222",
		},
		notes: []string{"changed twilioFromNumber +1 (555) 000-1111 -> +15550001111", "dropped twilioMessagingServiceSID=MG1"},
	},
	{
		name: "pushbullet", provider: "pushbullet", wantType: "pushbullet",
		kuma: map[string]any{"pushbulletAccessToken": "S3CRET-pb"},
		want: map[string]any{
			"pushbullet_access_token": "S3CRET-pb", "pushbullet_device_id": "", "pushbullet_channel_tag": "", "pushbullet_custom_template": "",
		},
	},
	{
		name: "pagertree", provider: "PagerTree", wantType: "pagertree",
		kuma: map[string]any{
			"pagertreeIntegrationUrl": "https://api.pagertree.com/integration/int_S3CRET", "pagertreeUrgency": "high", "pagertreeAutoResolve": "resolve",
		},
		want: map[string]any{
			"integrationUrl": "https://api.pagertree.com/integration/int_S3CRET", "urgency": "high", "autoResolve": true, "authToken": "",
		},
	},
	{
		// Unset, Kuma resolves nothing
		name: "pagertree with defaults", provider: "PagerTree", wantType: "pagertree",
		kuma: map[string]any{"pagertreeIntegrationUrl": "https://api.pagertree.com/integration/int_S3CRET"},
		want: map[string]any{
			"integrationUrl": "https://api.pagertree.com/integration/int_S3CRET", "urgency": "medium", "autoResolve": false, "authToken": "",
		},
	},
	{
		name: "line", provider: "line", wantType: "line",
		kuma: map[string]any{"lineChannelAccessToken": "S3CRET-line", "lineUserID": "U123"},
		want: map[string]any{"channel_access_token": "S3CRET-line", "user_id": "U123", "template": ""},
	},
	{
		name: "teams", provider: "teams", wantType: "teams",
		kuma:  map[string]any{"webhookUrl": "https://prod.logic.azure.com/workflows/S3CRET", "teamsEnableTags": true},
		want:  map[string]any{"webhook_url": "https://prod.logic.azure.com/workflows/S3CRET", "server_url": ""},
		notes: []string{"dropped teamsEnableTags=true"},
	},
	{
		name: "waha", provider: "waha", wantType: "whatsapp",
		kuma: map[string]any{
			"wahaApiUrl": "http://waha:3000/", "wahaApiKey": "S3CRET-waha", "wahaSession": "default", "wahaChatId": "15550001111@c.us",
		},
		want: map[string]any{
			"server_url": "http://waha:3000/", "api_key": "S3CRET-waha", "session": "default", "phone_number": "15550001111@c.us",
			"use_template": false, "template": "", "custom_message": kumaMessage,
		},
	},
}

// AC3: each provider of Kuma that Peekaping has comes over with its config, and what has no place
// is named
func TestConvert_MapsEveryProviderPeekapingHas(t *testing.T) {
	eachVersion(t, func(t *testing.T, db *kumaimporttest.DB) {
		refs := make([]string, len(providerCases))
		for i, tc := range providerCases {
			refs[i] = ref(db.Insert("notification", kumaChannelRow(tc.name, tc.provider, tc.kuma)))
		}

		result := convert(t, db)

		channels := map[string]workspaceport.NotificationChannel{}
		for _, channel := range result.Document.NotificationChannels {
			channels[channel.Ref] = channel
		}
		for i, tc := range providerCases {
			t.Run(tc.name, func(t *testing.T) {
				channel, found := channels[refs[i]]
				require.True(t, found, "left out: %v", noteLines(result, refs[i]))
				assert.Equal(t, tc.name, channel.Name)
				assert.Equal(t, tc.wantType, channel.Type)
				assert.True(t, channel.Active)
				assert.False(t, channel.IsDefault)
				want, err := json.Marshal(tc.want)
				require.NoError(t, err)
				assert.JSONEq(t, string(want), channel.Config.String())
				assert.ElementsMatch(t, tc.notes, noteLines(result, refs[i]))
			})
		}
	})
}
