package kumaimport

import (
	"bytes"
	"cmp"
	"encoding/json"
	"regexp"
	"strconv"
	"strings"
)

func webhookChannel(k kumaChannel) map[string]any {
	contentType, body := webhookBody(k)
	headers := k.text("webhookAdditionalHeaders")
	if contentType == "custom" {
		headers = withFormContentType(headers)
	}
	return map[string]any{
		"webhook_url": k.trimmed("webhookURL"), "webhook_content_type": contentType, "webhook_custom_body": body,
		"webhook_additional_headers": headers, "webhook_signing_secret": "",
	}
}

// webhookBody is the content type and the custom body. Peekaping only posts, and its own body has the
// keys of Kuma's with other contents, which what reads it has to know.
func webhookBody(k kumaChannel) (contentType, body string) {
	get := strings.EqualFold(k.text("httpMethod"), "get")
	if get {
		k.about.dropped("httpMethod", "get")
	}
	switch kind := k.text("webhookContentType"); {
	case !get && kind == "custom" && k.text("webhookCustomBody") != "":
		if body = k.template("webhookCustomBody", k.text("webhookCustomBody")); body == "" {
			return "json", ""
		}
		return "custom", body
	case !get && kind == "form-data":
		contentType = "form-data"
	default:
		contentType = "json"
	}
	k.about.changed("payload", "Uptime Kuma", "Peekaping")
	return contentType, ""
}

// withFormContentType adds the content type Kuma's HTTP client gives a custom body to headers that
// name none, since Peekaping says text/plain. Headers that aren't a JSON object stay as they are.
func withFormContentType(headers string) string {
	object := map[string]any{}
	if headers != "" {
		var ok bool
		if object, ok = channelValues(headers); !ok {
			return headers
		}
	}
	for name := range object {
		if strings.EqualFold(name, "Content-Type") {
			return headers
		}
	}
	object["Content-Type"] = "application/x-www-form-urlencoded"
	var out bytes.Buffer
	encoder := json.NewEncoder(&out)
	encoder.SetEscapeHTML(false)
	if err := encoder.Encode(object); err != nil {
		return headers
	}
	return strings.TrimSpace(out.String())
}

func ntfyChannel(k kumaChannel) map[string]any {
	k.dropSecret("ntfyIcon")
	k.drop("ntfyCall")
	config := map[string]any{
		"server_url": cmp.Or(k.trimmed("ntfyserverurl"), "https://ntfy.sh"), "topic": k.text("ntfytopic"),
		"username": "", "password": "", "token": "", "priority": ntfyPriority(k), "tags": "", "ignore_tls_errors": false,
	}
	ntfyLogin(k, config)
	title, message := "", ""
	if k.on("ntfyUseTemplate") {
		title = k.lineTemplate("ntfyCustomTitle", k.trimmed("ntfyCustomTitle"))
		message = k.template("ntfyCustomMessage", k.trimmed("ntfyCustomMessage"))
	}
	// Without a title of its own the channel takes the form's, which names the monitor
	config["title"], config["custom_message"] = cmp.Or(title, "Peekaping Alert - {{ name }}"), message
	return config
}

// ntfyPriority is the priority of a Down, which is the one that matters: Peekaping has one for all.
// Kuma's Down is one above the priority when it has none of its own, and its priority 4 when unset.
func ntfyPriority(k kumaChannel) int {
	up := cmp.Or(k.number("ntfyPriority"), 4)
	down := cmp.Or(k.number("ntfyPriorityDown"), min(up+1, max(up, 5)))
	priority := min(max(down, 1), 5)
	if priority != up {
		k.about.changed("ntfyPriority", strconv.Itoa(up), strconv.Itoa(priority))
	}
	return priority
}

// ntfyLogin sets how the channel logs in. Peekaping sends nothing with half a login, so such a
// channel comes over without one.
func ntfyLogin(k kumaChannel, config map[string]any) {
	method := k.text("ntfyAuthenticationMethod")
	username, password, token := k.text("ntfyusername"), k.text("ntfypassword"), k.text("ntfyaccesstoken")
	config["authentication_type"] = "none"
	switch {
	case method == "usernamePassword" && username != "" && password != "":
		config["authentication_type"], config["username"], config["password"] = "basic", username, password
	case method == "accessToken" && token != "":
		config["authentication_type"], config["token"] = "token", token
	case method == "usernamePassword" || method == "accessToken":
		k.about.changed("ntfyAuthenticationMethod", method, "none")
	}
}

func gotifyChannel(k kumaChannel) map[string]any {
	// Kuma takes 8 for none and for 0
	priority := k.within("gotifyPriority", cmp.Or(k.number("gotifyPriority"), 8), 0, 10)
	return map[string]any{
		"server_url": k.trimmed("gotifyserverurl"), "application_token": k.text("gotifyapplicationToken"),
		"priority": priority, "title": "", "custom_message": templateMessage,
	}
}

func pushoverChannel(k kumaChannel) map[string]any {
	return map[string]any{
		"pushover_user_key": k.text("pushoveruserkey"), "pushover_app_token": k.text("pushoverapptoken"),
		"pushover_device": k.text("pushoverdevice"), "pushover_title": k.text("pushovertitle"),
		"pushover_priority": k.within("pushoverpriority", k.number("pushoverpriority"), -2, 2),
		"pushover_sounds":   k.text("pushoversounds"), "pushover_sounds_up": k.text("pushoversounds_up"),
		"pushover_ttl": k.within("pushoverttl", k.number("pushoverttl"), 0, 1e9),
	}
}

func pushbulletChannel(k kumaChannel) map[string]any {
	return map[string]any{
		"pushbullet_access_token": k.text("pushbulletAccessToken"), "pushbullet_device_id": "",
		"pushbullet_channel_tag": "", "pushbullet_custom_template": "",
	}
}

var (
	e164 = regexp.MustCompile(`^\+[1-9]\d{1,14}$`)
	// phonePunctuation is what people write in a phone number that isn't part of it
	phonePunctuation = strings.NewReplacer(" ", "", "-", "", "(", "", ")", "", ".", "")
)

func twilioChannel(k kumaChannel) map[string]any {
	k.drop("twilioMessagingServiceSID")
	return map[string]any{
		"twilio_account_sid": k.trimmed("twilioAccountSID"), "twilio_api_key": k.text("twilioApiKey"),
		"twilio_auth_token":  k.text("twilioAuthToken"),
		"twilio_from_number": phoneNumber(k, "twilioFromNumber"), "twilio_to_number": phoneNumber(k, "twilioToNumber"),
	}
}

// phoneNumber is a number as Peekaping takes it, without punctuation. What still isn't one stays,
// for the check to refuse.
func phoneNumber(k kumaChannel, key string) string {
	written := k.text(key)
	number := phonePunctuation.Replace(written)
	if number == written || !e164.MatchString(number) {
		return written
	}
	k.about.changed(key, written, number)
	return number
}
