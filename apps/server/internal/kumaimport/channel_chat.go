package kumaimport

import (
	"cmp"
	"net/url"
	"strings"
)

func telegramChannel(k kumaChannel) map[string]any {
	template, mode := telegramTemplate(k)
	return map[string]any{
		"bot_token": k.text("telegramBotToken"), "chat_id": k.text("telegramChatID"),
		"message_thread_id": k.text("telegramMessageThreadID"),
		"server_url":        cmp.Or(k.trimmed("telegramServerUrl"), "https://api.telegram.org"),
		"use_template":      true, "template": orMessage(template), "template_parse_mode": mode,
		"send_silently": k.on("telegramSendSilently"), "protect_content": k.on("telegramProtectContent"),
	}
}

// telegramTemplate is the template and its parse mode, or "" and plain. Kuma escapes the values it
// puts in a MarkdownV2 template and Peekaping doesn't, so Telegram would refuse the message of one
// with a variable.
func telegramTemplate(k kumaChannel) (template, mode string) {
	template, mode = k.text("telegramTemplate"), cmp.Or(k.text("telegramTemplateParseMode"), "plain")
	if !k.on("telegramUseTemplate") || template == "" {
		return "", "plain"
	}
	usable := mode == "plain" || mode == "HTML" || mode == "MarkdownV2" && !strings.Contains(template, "{{")
	if !usable {
		k.about.dropped("telegramTemplate", "")
		return "", "plain"
	}
	if template = k.template("telegramTemplate", template); template == "" {
		mode = "plain"
	}
	return template, mode
}

// slackChannel has no note for slackIncludeGroupName: on is Kuma's default, and off is what
// Peekaping does
func slackChannel(k kumaChannel) map[string]any {
	template := k.templateWhen("slackUseTemplate", "slackTemplate")
	config := map[string]any{
		"slack_webhook_url": k.trimmed("slackwebhookURL"), "slack_bot_token": "",
		"slack_username": k.text("slackusername"), "slack_icon_emoji": k.text("slackiconemo"),
		"slack_channel": k.text("slackchannel"), "slack_channel_notify": k.on("slackchannelnotify"),
		// Kuma sends a template's text alone, without the blocks of a rich message
		"slack_rich_message": k.on("slackrichmessage") && template == "",
	}
	// A rich message names the monitor. The web form has no field for a template.
	if template != "" || !k.on("slackrichmessage") {
		config["use_template"], config["template"] = true, orMessage(template)
	}
	return config
}

func mattermostChannel(k kumaChannel) map[string]any {
	icon := k.trimmed("mattermosticonurl")
	if address, err := url.Parse(icon); icon != "" && (err != nil || address.Host == "") {
		k.about.dropped("mattermosticonurl", "")
		icon = ""
	}
	return map[string]any{
		"webhook_url": k.trimmed("mattermostWebhookUrl"), "username": k.text("mattermostusername"),
		"channel": k.text("mattermostchannel"), "icon_url": icon, "icon_emoji": k.text("mattermosticonemo"),
		"use_template": false, "template": "",
	}
}

func matrixChannel(k kumaChannel) map[string]any {
	return map[string]any{
		"homeserver_url": k.trimmed("homeserverUrl"), "internal_room_id": k.text("internalRoomId"),
		"access_token": k.text("accessToken"), "custom_message": orMessage(k.templateWhen("matrixUseTemplate", "matrixTemplate")),
	}
}

// discordThreadTypes are Peekaping's names for where Kuma's message goes
var discordThreadTypes = map[string]string{"createNewForumPost": "send_to_new_forum_post", "postToThread": "send_to_thread"}

// discordChannel has no note for disableUrl: off is Kuma's default, and on, which hides the
// monitor's address, is what Peekaping does
func discordChannel(k kumaChannel) map[string]any {
	k.dropOn("discordSuppressNotifications")
	kind := cmp.Or(discordThreadTypes[k.text("discordChannelType")], "send_to_channel")
	threadName, threadID := "", ""
	switch kind {
	case "send_to_new_forum_post":
		threadName = k.text("postName")
	case "send_to_thread":
		threadID = k.text("threadId")
	}
	return map[string]any{
		"webhook_url":           k.trimmed("discordWebhookUrl"),
		"bot_display_name":      cmp.Or(k.text("discordUsername"), "Peekaping"),
		"custom_message_prefix": discordPrefix(k), "message_type": kind, "thread_name": threadName, "thread_id": threadID,
	}
}

// discordPrefix is the text before the message. Peekaping has Kuma's normal format only, and Kuma
// sends the prefix with no other.
func discordPrefix(k kumaChannel) string {
	format := k.text("discordMessageFormat")
	if format == "" && k.on("discordUseMessageTemplate") {
		format = "custom"
	}
	switch {
	case format == "minimalist":
		k.about.dropped("discordMessageFormat", format)
	case format == "custom" && k.trimmed("discordMessageTemplate") != "":
		k.about.dropped("discordMessageTemplate", "")
	default:
		return k.text("discordPrefixMessage")
	}
	return ""
}

func googleChatChannel(k kumaChannel) map[string]any {
	if k.on("googleChatUseTemplate") {
		k.dropSecret("googleChatTemplate")
	}
	if k.number("googleChatMaxRetries") > 1 {
		k.drop("googleChatMaxRetries")
	}
	return map[string]any{"webhook_url": k.trimmed("googleChatWebhookURL")}
}

func teamsChannel(k kumaChannel) map[string]any {
	k.dropOn("teamsEnableTags")
	return map[string]any{"webhook_url": k.trimmed("webhookUrl"), "server_url": ""}
}

func wecomChannel(k kumaChannel) map[string]any {
	k.drop("weComMentionedMobileList")
	address := ""
	if key := k.trimmed("weComBotKey"); key != "" {
		address = "https://qyapi.weixin.qq.com/cgi-bin/webhook/send?key=" + url.QueryEscape(key)
	}
	return map[string]any{"webhook_url": address, "custom_message": ""}
}

func lineChannel(k kumaChannel) map[string]any {
	return map[string]any{
		"channel_access_token": k.text("lineChannelAccessToken"), "user_id": k.text("lineUserID"), "template": "",
	}
}

func signalChannel(k kumaChannel) map[string]any {
	return map[string]any{
		"signal_url": k.trimmed("signalURL"), "signal_number": k.text("signalNumber"),
		"signal_recipients": k.text("signalRecipients"), "custom_message": orMessage(k.templateWhen("signalUseTemplate", "signalTemplate")),
	}
}

// Peekaping's WhatsApp channel speaks the API of WAHA
func wahaChannel(k kumaChannel) map[string]any {
	return map[string]any{
		"server_url": k.trimmed("wahaApiUrl"), "api_key": k.text("wahaApiKey"), "session": k.text("wahaSession"),
		"phone_number": k.text("wahaChatId"), "use_template": false, "template": "", "custom_message": templateMessage,
	}
}

// wahaRefusal refuses a chat id that Peekaping would send as another: it takes the punctuation of a
// phone number out, and the id of an older group has a dash
func wahaRefusal(k kumaChannel) string {
	chat := k.text("wahaChatId")
	if strings.Contains(chat, "@") && strings.ContainsAny(chat, " -()+") {
		return "Peekaping removes the dashes of a chat id, so it can't send to this WhatsApp chat"
	}
	return ""
}
