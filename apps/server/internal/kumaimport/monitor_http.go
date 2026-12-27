package kumaimport

import (
	"bytes"
	"cmp"
	"encoding/base64"
	"encoding/json"
	"encoding/xml"
	"net/url"
	"regexp"
	"strconv"
	"strings"
)

// httpConfig is the config of the three HTTP types
func httpConfig(b *monitorBuild) {
	b.config["url"] = strings.TrimSpace(b.r.text("url"))
	b.config["method"] = cmp.Or(strings.ToUpper(b.r.text("method")), "GET")
	b.config["ignore_tls_errors"] = b.r.flag("ignore_tls")
	b.config["check_cert_expiry"] = b.r.flag("expiry_notification")
	b.config["max_redirects"] = b.maxRedirects()
	b.config["accepted_statuscodes"] = b.statusCodes()
	h := b.headers(false)
	b.body(h)
	b.auth(h)
	b.config["headers"] = h.text()
	b.dropHTTPExtras()
}

func keywordConfig(b *monitorBuild) {
	httpConfig(b)
	b.config["keyword"] = b.r.text("keyword")
	b.config["invert_keyword"] = b.r.flag("invert_keyword")
	b.config["keyword_is_regex"] = false
}

// maxRedirectsOfForm is the most redirects Peekaping's form takes
const maxRedirectsOfForm = 30

func (b *monitorBuild) maxRedirects() int {
	if b.r.null("maxredirects") {
		return 10
	}
	from := b.r.integer("maxredirects")
	to := min(max(from, 0), maxRedirectsOfForm)
	if to != from {
		b.changed("maxredirects", strconv.Itoa(from), strconv.Itoa(to))
	}
	return to
}

// dropHTTPExtras notes the settings of Kuma's HTTP monitors that Peekaping doesn't have
func (b *monitorBuild) dropHTTPExtras() {
	if family := b.r.text("ip_family"); family != "" {
		b.dropped("ip_family", family)
	}
	if b.r.flag("cache_bust") {
		b.dropped("cache_bust", "true")
	}
	saves := b.r.flag("save_response")
	savesErrors := b.r.null("save_error_response") || b.r.flag("save_error_response")
	if saves {
		b.dropped("save_response", "true")
	}
	if !savesErrors {
		b.dropped("save_error_response", "false")
	}
	if length := b.r.integer("response_max_length"); !b.r.null("response_max_length") && length != 1024 && (saves || savesErrors) {
		b.dropped("response_max_length", strconv.Itoa(length))
	}
}

// statusCodes are the codes Kuma accepts, as Peekaping writes them: a whole class such as "2XX" or
// single codes. Kuma accepts none for an empty list, and so does Peekaping.
func (b *monitorBuild) statusCodes() []string {
	var ranges []any
	if err := b.r.decode("accepted_statuscodes_json", &ranges); err != nil || ranges == nil {
		b.changed("accepted_statuscodes", "", "2XX")
		return []string{"2XX"}
	}
	var accepted [600]bool
	for _, r := range ranges {
		text, _ := r.(string)
		accept(&accepted, strings.Split(text, "-"))
	}
	codes := []string{}
	for class := 1; class <= 5; class++ {
		codes = append(codes, codesOfClass(&accepted, class)...)
	}
	return codes
}

// accept marks the codes of one entry of Kuma's list: a code, or the first and last of a range. Of
// a range's codes below 200 only 101 can end a request.
func accept(accepted *[600]bool, ends []string) {
	if len(ends) > 2 {
		return
	}
	from, fromOK := leadingNumber(ends[0])
	to, toOK := leadingNumber(ends[len(ends)-1])
	if !fromOK || !toOK {
		return
	}
	for code := max(from, 100); code <= min(to, 599); code++ {
		accepted[code] = accepted[code] || len(ends) == 1 || code >= 200 || code == 101
	}
}

func codesOfClass(accepted *[600]bool, class int) []string {
	codes := []string{}
	for code := class * 100; code < class*100+100; code++ {
		if accepted[code] {
			codes = append(codes, strconv.Itoa(code))
		}
	}
	if len(codes) == 100 {
		return []string{strconv.Itoa(class) + "XX"}
	}
	return codes
}

var numberStart = regexp.MustCompile(`^\s*[+-]?\d+`)

// leadingNumber reads a number as Kuma does, with JavaScript's parseInt: what follows it is ignored
func leadingNumber(text string) (int, bool) {
	n, err := strconv.Atoi(strings.TrimSpace(numberStart.FindString(text)))
	return n, err == nil
}

// headers are the headers of an HTTP monitor. Kuma's JSON stays as it is written unless something
// in it has to change.
type headers struct {
	written string
	values  map[string]string
	changed bool
}

// has reports whether there is a header of the name, whatever its case
func (h *headers) has(name string) bool {
	for key := range h.values {
		if strings.EqualFold(key, name) {
			return true
		}
	}
	return false
}

func (h *headers) set(name, value string) {
	if h.values != nil {
		h.values[name], h.changed = value, true
	}
}

// setDefault adds the header unless the monitor has its own
func (h *headers) setDefault(name, value string) {
	if !h.has(name) {
		h.set(name, value)
	}
}

func (h *headers) text() string {
	if !h.changed {
		return h.written
	}
	if len(h.values) == 0 {
		return ""
	}
	// a map of strings can't fail to marshal
	text, _ := json.Marshal(h.values)
	return string(text)
}

// headers reads the column. JSON that is broken is kept, without values: Kuma couldn't send it
// either, and the check of the document names the monitor. sendsHost says that the check of Peekaping
// can send a Host header of the monitor's own.
func (b *monitorBuild) headers(sendsHost bool) *headers {
	written := b.r.text("headers")
	if strings.TrimSpace(written) == "" {
		return &headers{values: map[string]string{}}
	}
	if !json.Valid([]byte(written)) {
		return &headers{written: written}
	}
	var object map[string]any
	decoder := json.NewDecoder(bytes.NewReader([]byte(written)))
	decoder.UseNumber()
	if decoder.Decode(&object) != nil {
		b.dropped("headers", "")
	}
	h := &headers{written: written, values: map[string]string{}}
	if object == nil {
		h.written = ""
	}
	for name, value := range object {
		b.header(h, name, value, sendsHost)
	}
	return h
}

// header takes one header of Kuma's object. Go sends no Host header of an HTTP request's headers.
func (b *monitorBuild) header(h *headers, name string, value any, sendsHost bool) {
	text, isText := value.(string)
	switch {
	case !sendsHost && strings.EqualFold(name, "Host"):
		b.dropped("headers.Host", "")
		h.changed = true
	case isText:
		h.values[name] = text
	case value == nil || value == false:
		h.changed = true
	default:
		encoded, _ := json.Marshal(value)
		h.set(name, string(encoded))
	}
}

// bodyTypes are the encodings Kuma sends a body in, with the Content-Type it gives each
var bodyTypes = map[string]string{
	"json": "application/json",
	"form": "application/x-www-form-urlencoded",
	"xml":  "text/xml; charset=utf-8",
}

// bodyParsers are the checks of Peekaping that Kuma doesn't make on the body it sends
var bodyParsers = map[string]func(body string) error{
	"form": func(body string) error { _, err := url.ParseQuery(body); return err },
	"xml":  func(body string) error { return xml.Unmarshal([]byte(body), new(any)) },
}

// body maps the body and its encoding. One that Peekaping wouldn't take in its encoding is sent as
// text, with Kuma's Content-Type.
func (b *monitorBuild) body(h *headers) {
	encoding, body := cmp.Or(b.r.text("http_body_encoding"), "json"), b.r.text("body")
	if strings.TrimSpace(body) == "" {
		body = ""
	}
	contentType, sent := bodyTypes[encoding]
	if !sent {
		if body != "" {
			b.dropped("http_body_encoding", encoding)
		}
		encoding, body = "json", ""
	}
	if parse := bodyParsers[encoding]; body != "" && parse != nil && parse(body) != nil {
		h.setDefault("Content-Type", contentType)
		encoding = "text"
	}
	// Peekaping's own Content-Type for XML is application/xml
	if body != "" && encoding == "xml" {
		h.setDefault("Content-Type", contentType)
	}
	b.config["encoding"], b.config["body"] = encoding, body
}

// authMethods are the ways Kuma signs a request in; any other does nothing
var authMethods = map[string]func(b *monitorBuild, h *headers){
	"basic":     basicAuth,
	"bearer":    bearerAuth,
	"ntlm":      ntlmAuth,
	"oauth2-cc": oauthAuth,
	"mtls":      mtlsAuth,
}

func (b *monitorBuild) auth(h *headers) {
	b.config["authMethod"] = "none"
	if add, ok := authMethods[b.r.text("auth_method")]; ok {
		add(b, h)
	}
}

func (b *monitorBuild) credentials(method, user, password string) {
	b.config["authMethod"] = method
	b.config["basic_auth_user"], b.config["basic_auth_pass"] = user, password
}

// In Kuma a header of the monitor's own wins over the one of its auth method, and in Peekaping the
// auth method wins. So with such a header there is no auth method.

// basicAuth is a header for credentials that Peekaping's basic auth doesn't take, since one of them
// is empty
func basicAuth(b *monitorBuild, h *headers) {
	if h.has("Authorization") {
		return
	}
	user, password := b.r.text("basic_auth_user"), b.r.text("basic_auth_pass")
	if user != "" && password != "" {
		b.credentials("basic", user, password)
		return
	}
	h.set("Authorization", "Basic "+base64.StdEncoding.EncodeToString([]byte(user+":"+password)))
	b.changed("auth_method", "basic", "header")
}

// bearerAuth is a header, since Peekaping has no bearer auth
func bearerAuth(b *monitorBuild, h *headers) {
	if h.has("Authorization") {
		return
	}
	h.set("Authorization", "Bearer "+b.r.text("bearer_token"))
	b.changed("auth_method", "bearer", "header")
}

// ntlmAuth fills the domain and the workstation, which Kuma can do without and Peekaping's check of
// a config can't. Peekaping signs in with the domain that the server names and sends no workstation,
// so what stands in for them changes little.
func ntlmAuth(b *monitorBuild, _ *headers) {
	user, domain := b.r.text("basic_auth_user"), b.r.text("auth_domain")
	if before, after, found := strings.Cut(user, `\`); domain == "" && found {
		domain, user = before, after
	}
	if domain == "" {
		domain = "."
		b.changed("auth_domain", "", domain)
	}
	workstation := b.r.text("auth_workstation")
	if workstation == "" {
		workstation = "WORKSTATION"
		b.changed("auth_workstation", "", workstation)
	}
	b.credentials("ntlm", user, b.r.text("basic_auth_pass"))
	b.config["authDomain"], b.config["authWorkstation"] = domain, workstation
}

func oauthAuth(b *monitorBuild, h *headers) {
	if h.has("Authorization") {
		return
	}
	b.config["authMethod"] = "oauth2-cc"
	b.config["oauth_auth_method"] = cmp.Or(b.r.text("oauth_auth_method"), "client_secret_basic")
	for _, key := range []string{"oauth_token_url", "oauth_client_id", "oauth_client_secret", "oauth_scopes"} {
		b.config[key] = b.r.text(key)
	}
	if b.r.text("oauth_audience") != "" {
		b.dropped("oauth_audience", "")
	}
}

// mtlsAuth takes the certificate and key. Peekaping has a CA of its own only with them.
func mtlsAuth(b *monitorBuild, _ *headers) {
	certificate, key, ca := b.r.text("tls_cert"), b.r.text("tls_key"), b.r.text("tls_ca")
	if certificate == "" && key == "" {
		if ca != "" {
			b.dropped("tls_ca", "")
		}
		return
	}
	b.config["authMethod"] = "mtls"
	b.config["tlsCert"], b.config["tlsKey"] = certificate, key
	if ca != "" {
		b.config["tlsCa"] = ca
	}
}
