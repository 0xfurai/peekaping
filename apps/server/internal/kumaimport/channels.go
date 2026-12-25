package kumaimport

import (
	"cmp"
	"encoding/json"
	"strings"

	"peekaping/internal/modules/workspaceport"
)

// channelProvider is how the channels of one provider of Kuma come over
type channelProvider struct {
	// kind is Peekaping's channel type
	kind string
	// config is the config in Peekaping. It holds every field of the type's web form, since the form
	// fills a field that is missing with a default of its own.
	config func(kumaChannel) map[string]any
	// refusal is why a channel of the provider can't come over although its config would be valid,
	// or "". A nil one refuses nothing.
	refusal func(kumaChannel) string
}

// channelProviders are the providers of Kuma that Peekaping has, by Kuma's name for them
var channelProviders = map[string]channelProvider{
	"smtp":          {kind: "smtp", config: smtpChannel, refusal: smtpRefusal},
	"SendGrid":      {kind: "sendgrid", config: sendgridChannel},
	"telegram":      {kind: "telegram", config: telegramChannel},
	"slack":         {kind: "slack", config: slackChannel},
	"mattermost":    {kind: "mattermost", config: mattermostChannel},
	"matrix":        {kind: "matrix", config: matrixChannel},
	"discord":       {kind: "discord", config: discordChannel},
	"GoogleChat":    {kind: "google_chat", config: googleChatChannel},
	"teams":         {kind: "teams", config: teamsChannel},
	"WeCom":         {kind: "wecom", config: wecomChannel},
	"line":          {kind: "line", config: lineChannel},
	"signal":        {kind: "signal", config: signalChannel},
	"waha":          {kind: "whatsapp", config: wahaChannel, refusal: wahaRefusal},
	"PagerDuty":     {kind: "pagerduty", config: pagerdutyChannel},
	"Opsgenie":      {kind: "opsgenie", config: opsgenieChannel},
	"PagerTree":     {kind: "pagertree", config: pagertreeChannel},
	"GrafanaOncall": {kind: "grafana_oncall", config: grafanaOncallChannel},
	"webhook":       {kind: "webhook", config: webhookChannel},
	"ntfy":          {kind: "ntfy", config: ntfyChannel},
	"gotify":        {kind: "gotify", config: gotifyChannel},
	"pushover":      {kind: "pushover", config: pushoverChannel},
	"pushbullet":    {kind: "pushbullet", config: pushbulletChannel},
	"twilio":        {kind: "twilio", config: twilioChannel},
}

// maxChannelName is what the column of Peekaping holds
const maxChannelName = 255

// channel maps one row of the notification table. For a channel of a provider Peekaping doesn't
// have it says false and gives a note with no Monitors, which the caller fills in and adds. Every
// other note it adds itself. IsDefault, Active and Ref come over too.
func (c *converter) channel(r row) (channel workspaceport.NotificationChannel, skipped *workspaceport.Change) {
	ref, name := r.ref(), strings.TrimSpace(r.text("name"))
	leftOut := func(kind, name, reason string) *workspaceport.Change {
		return &workspaceport.Change{Kind: kind, Record: workspaceport.RecordNotificationChannel, Ref: ref, Name: name, Reason: reason}
	}
	values, ok := channelValues(r.text("config"))
	if !ok {
		return channel, leftOut(NoteSkippedInvalid, name, "the config is not a JSON object")
	}
	provider, _ := values["type"].(string)
	if provider == "" {
		return channel, leftOut(NoteSkippedInvalid, name, "the config names no provider")
	}
	mapping, found := channelProviders[provider]
	if !found {
		return channel, leftOut(NoteChannelSkippedProvider, cmp.Or(name, provider), provider)
	}
	if mapping.refusal != nil {
		if reason := mapping.refusal(kumaChannel{values: values}); reason != "" {
			return channel, leftOut(NoteSkippedInvalid, cmp.Or(name, provider), reason)
		}
	}
	name = c.fitName(workspaceport.RecordNotificationChannel, ref, r.text("name"), provider, 1, maxChannelName)
	config, err := json.Marshal(mapping.config(kumaChannel{values: values, about: c.about(workspaceport.RecordNotificationChannel, ref, name)}))
	if err != nil {
		return channel, leftOut(NoteSkippedInvalid, name, "the config can't be written")
	}
	return workspaceport.NotificationChannel{
		Ref: ref, Name: name, Type: mapping.kind, Config: config, SensitiveFields: []string{},
		Active: r.null("active") || r.flag("active"), IsDefault: r.flag("is_default"),
	}, nil
}
