package kumaimport

import (
	"cmp"
	"regexp"
	"strings"
)

// Kuma's {{ status }} and {{ msg }} in what Peekaping's templates have. Kuma's message names the
// monitor and the status before the message of the check, and Peekaping's msg is that alone. A
// notification without a status is a test or a certificate's, whose message stands alone in both.
const (
	templateStatus  = `{% if status == 'UP' %}✅ Up{% elsif status == 'DOWN' %}🔴 Down{% else %}⚠️ Test{% endif %}`
	templateMessage = `{% if status == 'UP' %}[{{ name }}] [✅ Up] {% elsif status == 'DOWN' %}[{{ name }}] [🔴 Down] {% endif %}{{ msg }}`
)

var (
	templateTag = regexp.MustCompile(`(?s)\{\{(.*?)\}\}|\{%(.*?)%\}`)
	// bracketKey is ['name'] or ["name"], which is .name
	bracketKey = regexp.MustCompile(`\[\s*(?:'(\w+)'|"(\w+)")\s*\]`)
)

// templateOutputs are the variables of Kuma that Peekaping's templates give exactly, and
// templateStatements the tags
var (
	templateOutputs = map[string]string{
		"msg":  templateMessage,
		"name": "{{ name }}", "NAME": "{{ name }}", "monitorJSON.name": "{{ name }}",
		"status": templateStatus, "STATUS": templateStatus,
		"heartbeatJSON.msg": "{{ msg }}", "heartbeatJSON.status": "{{ heartbeat.status }}",
	}
	templateStatements = map[string]string{
		"if monitorJSON": "{% if monitor %}", "if heartbeatJSON": "{% if heartbeat %}",
		"else": "{% else %}", "endif": "{% endif %}",
	}
)

// translateTemplate rewrites a template of Kuma's as one of Peekaping's that gives the same text. It
// says false for one that uses anything else than the variables and tags above.
func translateTemplate(template string) (string, bool) {
	var out strings.Builder
	end := 0
	for _, at := range templateTag.FindAllStringSubmatchIndex(template, -1) {
		text := template[end:at[0]]
		tag, known := translateTag(template, at)
		if !known || hasTemplateTag(text) {
			return "", false
		}
		out.WriteString(text + tag)
		end = at[1]
	}
	if hasTemplateTag(template[end:]) {
		return "", false
	}
	out.WriteString(template[end:])
	return out.String(), true
}

// translateTag is one output or tag, found at the indexes of templateTag's match
func translateTag(template string, at []int) (string, bool) {
	table, from := templateOutputs, at[2]
	to := at[3]
	if from < 0 {
		table, from, to = templateStatements, at[4], at[5]
	}
	inner := bracketKey.ReplaceAllString(template[from:to], ".$1$2")
	translated, known := table[strings.Join(strings.Fields(inner), " ")]
	return translated, known
}

// hasTemplateTag is whether text between tags opens one that doesn't close
func hasTemplateTag(text string) bool {
	return strings.Contains(text, "{{") || strings.Contains(text, "{%")
}

// template is the template of a field, rewritten, or "" with a note for one that can't be. A
// template is never given in a note, since it can hold a token.
func (k kumaChannel) template(key, template string) string {
	translated, ok := translateTemplate(template)
	if !ok {
		k.about.dropped(key, "")
	}
	return translated
}

// lineTemplate is template for a field that is sent as a header, which takes no line break
func (k kumaChannel) lineTemplate(key, template string) string {
	translated := k.template(key, strings.NewReplacer("\r\n", " ", "\n", " ", "\r", " ").Replace(template))
	return strings.ReplaceAll(translated, "{{ msg }}", "{{ msg | strip_newlines }}")
}

// orMessage is the template, or without one the message as Kuma sends it. Peekaping's own message
// of most channels doesn't name the monitor, and Kuma's does.
func orMessage(template string) string { return cmp.Or(template, templateMessage) }

// templateWhen is the template of a field that Kuma uses only when the switch is on
func (k kumaChannel) templateWhen(use, key string) string {
	if !k.on(use) {
		return ""
	}
	return k.template(key, k.text(key))
}
