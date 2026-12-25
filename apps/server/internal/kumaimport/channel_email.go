package kumaimport

import (
	"net/mail"
	"strings"
)

func smtpChannel(k kumaChannel) map[string]any {
	secure := k.on("smtpSecure")
	from := smtpSender(k)
	to, cc, bcc := smtpRecipients(k, from)
	smtpSecurity(k, secure)
	smtpExtras(k)
	subject := k.lineTemplate("customSubject", k.trimmed("customSubject"))
	body := k.template("customBody", k.trimmed("customBody"))
	// Peekaping sends the body as plain text
	if body != "" {
		k.dropOn("htmlBody")
	}
	return map[string]any{
		"smtp_host": k.trimmed("smtpHost"), "smtp_port": smtpPort(k, secure), "smtp_secure": secure,
		"username": k.text("smtpUsername"), "password": k.text("smtpPassword"),
		"from": from, "to": to, "cc": cc, "bcc": bcc, "custom_subject": subject, "custom_body": orMessage(body),
	}
}

// smtpRefusal refuses a server that is used without a login, which Peekaping's channel can't do
func smtpRefusal(k kumaChannel) string {
	if k.text("smtpUsername") == "" || k.text("smtpPassword") == "" {
		return "Peekaping's SMTP channel needs a username and a password"
	}
	return ""
}

// smtpPort is the port, or the one Kuma's mail library takes for none
func smtpPort(k kumaChannel, secure bool) int {
	switch port := k.number("smtpPort"); {
	case port != 0:
		return max(port, 0)
	case secure:
		return 465
	}
	return 587
}

// smtpSender is the From address without a name, which the web form doesn't take
func smtpSender(k kumaChannel) string {
	from := k.trimmed("smtpFrom")
	address, err := mail.ParseAddress(from)
	if err != nil || address.Address == from {
		return from
	}
	k.about.changed("smtpFrom", from, address.Address)
	return address.Address
}

// smtpRecipients are To, CC and BCC. Peekaping needs a To and Kuma doesn't: the CC becomes it, or
// with only a BCC the sender does, so that the others stay hidden.
func smtpRecipients(k kumaChannel, from string) (to, cc, bcc string) {
	to, cc, bcc = k.trimmed("smtpTo"), k.trimmed("smtpCC"), k.trimmed("smtpBCC")
	switch {
	case to != "":
	case cc != "":
		to, cc = cc, ""
		k.about.changed("smtpTo", "", to)
	case bcc != "":
		to = from
		k.about.changed("smtpTo", "", to)
	}
	return to, cc, bcc
}

// smtpSecurity notes what Peekaping can't turn off: the check of the certificate, and STARTTLS
func smtpSecurity(k kumaChannel, secure bool) {
	if !secure && k.on("smtpIgnoreSTARTTLS") {
		k.dropOn("smtpIgnoreSTARTTLS")
		return
	}
	k.dropOn("smtpIgnoreTLSError")
}

// smtpExtras notes the headers and the DKIM signature, which Kuma adds only with a domain
func smtpExtras(k kumaChannel) {
	if headers := strings.TrimSpace(k.text("smtpAdditionalHeaders")); headers != "" && headers != "{}" {
		k.about.dropped("smtpAdditionalHeaders", "")
	}
	if k.text("smtpDkimDomain") == "" {
		return
	}
	k.dropSecret("smtpDkimPrivateKey")
	for _, key := range []string{"smtpDkimDomain", "smtpDkimKeySelector", "smtpDkimHashAlgo", "smtpDkimheaderFieldNames", "smtpDkimskipFields"} {
		k.drop(key)
	}
}

// kumaSubject is the subject Kuma's form fills in for SendGrid
const kumaSubject = "Notification from Your Uptime Kuma"

func sendgridChannel(k kumaChannel) map[string]any {
	return map[string]any{
		"api_key": k.text("sendgridApiKey"), "from_email": k.trimmed("sendgridFromEmail"), "to_email": k.trimmed("sendgridToEmail"),
		"cc_email": k.text("sendgridCcEmail"), "bcc_email": k.text("sendgridBccEmail"), "subject": sendgridSubject(k),
	}
}

// sendgridSubject is the subject, which is plain text in Kuma and a template in Peekaping. In place
// of Kuma's own comes the one Peekaping's form fills in.
func sendgridSubject(k kumaChannel) string {
	const peekapingSubject = "{{ name }} - {{ status }}"
	switch subject := k.text("sendgridSubject"); {
	case subject == "" || subject == kumaSubject:
		return peekapingSubject
	case hasTemplateTag(subject):
		k.about.dropped("sendgridSubject", "")
		return peekapingSubject
	default:
		return subject
	}
}
