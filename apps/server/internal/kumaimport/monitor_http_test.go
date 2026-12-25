package kumaimport

import (
	"encoding/base64"
	"encoding/json"
	"testing"

	"peekaping/internal/kumaimport/kumaimporttest"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// configOf is the monitor's config of the imported row, and the notes
func configOf(t *testing.T, row kumaimporttest.Row) (map[string]any, []string) {
	t.Helper()
	m, notes := came(t, row)
	config := map[string]any{}
	require.NoError(t, json.Unmarshal(m.Config, &config))
	return config, said(notes)
}

// picked are the keys of the config
func picked(config map[string]any, keys ...string) map[string]any {
	found := map[string]any{}
	for _, key := range keys {
		if value, ok := config[key]; ok {
			found[key] = value
		}
	}
	return found
}

func TestMonitor_HTTPSettings(t *testing.T) {
	config, notes := configOf(t, httpRow(kumaimporttest.Row{
		"url": " https://shop.example.com/health ", "method": "post", "body": `{"a": 1}`, "headers": `{"X-Env": "prod"}`,
		"ignore_tls": 1, "expiry_notification": 1, "maxredirects": 0,
	}))

	assert.Equal(t, map[string]any{
		"url": "https://shop.example.com/health", "method": "POST", "body": `{"a": 1}`, "headers": `{"X-Env": "prod"}`,
		"encoding": "json", "ignore_tls_errors": true, "check_cert_expiry": true, "max_redirects": 0.0,
		"accepted_statuscodes": []any{"2XX"}, "authMethod": "none",
	}, config)
	assert.Empty(t, notes)

	config, notes = configOf(t, httpRow(kumaimporttest.Row{"maxredirects": 100}))
	assert.Equal(t, 30.0, config["max_redirects"])
	assert.Equal(t, []string{changedNote("maxredirects", "100", "30")}, notes)
}

// Kuma accepts single codes and ranges, Peekaping single codes and whole classes
func TestMonitor_AcceptedStatusCodes(t *testing.T) {
	for _, tc := range []struct {
		kuma  string
		codes []any
	}{
		{`["200-299"]`, []any{"2XX"}},
		{`["200-299","300-399","401"]`, []any{"2XX", "3XX", "401"}},
		{`["200-204"]`, []any{"200", "201", "202", "203", "204"}},
		{`["200-249","250-299"]`, []any{"2XX"}},
		{`["200","200-200", " 204 "]`, []any{"200", "204"}},
		{`["298-301"]`, []any{"298", "299", "300", "301"}},
		{`["100-199"]`, []any{"101"}},
		{`["100"]`, []any{"100"}},
		{`["500-999"]`, []any{"5XX"}},
		{`["299-200", "abc", 200, "1-2-3"]`, []any{}},
		{`[]`, []any{}},
	} {
		config, notes := configOf(t, httpRow(kumaimporttest.Row{"accepted_statuscodes_json": tc.kuma}))

		assert.Equal(t, tc.codes, config["accepted_statuscodes"], tc.kuma)
		assert.Empty(t, notes, tc.kuma)
	}

	config, notes := configOf(t, httpRow(kumaimporttest.Row{"accepted_statuscodes_json": "nonsense"}))
	assert.Equal(t, []any{"2XX"}, config["accepted_statuscodes"])
	assert.Equal(t, []string{changedNote("accepted_statuscodes", "", "2XX")}, notes)
}

func TestMonitor_BodyAndHeaders(t *testing.T) {
	for _, tc := range []struct {
		name  string
		row   kumaimporttest.Row
		want  map[string]any
		notes []string
	}{
		{"form", kumaimporttest.Row{"http_body_encoding": "form", "body": "a=1&b=2"},
			map[string]any{"encoding": "form", "body": "a=1&b=2", "headers": ""}, []string{}},
		{"xml keeps Kuma's content type", kumaimporttest.Row{"http_body_encoding": "xml", "body": "<a/>"},
			map[string]any{"encoding": "xml", "body": "<a/>", "headers": `{"Content-Type":"text/xml; charset=utf-8"}`}, []string{}},
		{"xml with its own content type", kumaimporttest.Row{"http_body_encoding": "xml", "body": "<a/>",
			"headers": `{"content-type": "application/soap+xml"}`},
			map[string]any{"encoding": "xml", "body": "<a/>", "headers": `{"content-type": "application/soap+xml"}`}, []string{}},
		{"a form that Peekaping can't parse goes as text", kumaimporttest.Row{"http_body_encoding": "form", "body": "a=%zz"},
			map[string]any{"encoding": "text", "body": "a=%zz", "headers": `{"Content-Type":"application/x-www-form-urlencoded"}`}, []string{}},
		{"xml that Peekaping can't parse goes as text", kumaimporttest.Row{"http_body_encoding": "xml", "body": "<a>"},
			map[string]any{"encoding": "text", "body": "<a>", "headers": `{"Content-Type":"text/xml; charset=utf-8"}`}, []string{}},
		{"a blank body is none", kumaimporttest.Row{"body": "  \n"}, map[string]any{"encoding": "json", "body": "", "headers": ""}, []string{}},
		{"no encoding is json", kumaimporttest.Row{"http_body_encoding": nil, "body": "[1]"},
			map[string]any{"encoding": "json", "body": "[1]", "headers": ""}, []string{}},
		{"an encoding Kuma sends no body for", kumaimporttest.Row{"http_body_encoding": "yaml", "body": "a: 1"},
			map[string]any{"encoding": "json", "body": "", "headers": ""}, []string{droppedNote("http_body_encoding", "yaml")}},
		{"header values that aren't text", kumaimporttest.Row{"headers": `{"A": 1.50, "B": true, "C": null, "D": false}`},
			map[string]any{"encoding": "json", "body": "", "headers": `{"A":"1.50","B":"true"}`}, []string{}},
		{"headers that aren't an object", kumaimporttest.Row{"headers": `["a"]`},
			map[string]any{"encoding": "json", "body": "", "headers": ""}, []string{droppedNote("headers", "")}},
		{"a Host header", kumaimporttest.Row{"headers": `{"host": "other.example.com", "A": "b"}`},
			map[string]any{"encoding": "json", "body": "", "headers": `{"A":"b"}`}, []string{droppedNote("headers.Host", "")}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			config, notes := configOf(t, httpRow(tc.row))

			assert.Equal(t, tc.want, picked(config, "encoding", "body", "headers"))
			assert.Equal(t, tc.notes, notes)
		})
	}

	// Kuma couldn't send these either, and the core names them
	for _, row := range []kumaimporttest.Row{{"body": "{"}, {"headers": "{"}} {
		note := leftOut(t, httpRow(row))
		assert.Equal(t, NoteSkippedInvalid, note.Kind)
	}
}

func TestMonitor_Auth(t *testing.T) {
	const certificate, key, ca = "-----BEGIN CERTIFICATE-----", "-----BEGIN PRIVATE KEY-----", "ca"
	header := func(value string) string { return `{"Authorization":"` + value + `"}` }
	basic := func(credentials string) string {
		return "Basic " + base64.StdEncoding.EncodeToString([]byte(credentials))
	}
	keys := []string{"authMethod", "headers", "basic_auth_user", "basic_auth_pass", "authDomain", "authWorkstation",
		"oauth_auth_method", "oauth_token_url", "oauth_client_id", "oauth_client_secret", "oauth_scopes", "tlsCert", "tlsKey", "tlsCa"}
	for _, tc := range []struct {
		name  string
		row   kumaimporttest.Row
		want  map[string]any
		notes []string
	}{
		{"none, with credentials left in the form", kumaimporttest.Row{"basic_auth_user": "u", "basic_auth_pass": "p"},
			map[string]any{"authMethod": "none", "headers": ""}, []string{}},
		{"basic", kumaimporttest.Row{"auth_method": "basic", "basic_auth_user": "u", "basic_auth_pass": "p"},
			map[string]any{"authMethod": "basic", "headers": "", "basic_auth_user": "u", "basic_auth_pass": "p"}, []string{}},
		{"basic with no password", kumaimporttest.Row{"auth_method": "basic", "basic_auth_user": "u"},
			map[string]any{"authMethod": "none", "headers": header(basic("u:"))}, []string{changedNote("auth_method", "basic", "header")}},
		{"a header of its own wins over basic", kumaimporttest.Row{"auth_method": "basic", "basic_auth_user": "u", "basic_auth_pass": "p",
			"headers": `{"authorization": "Token t"}`},
			map[string]any{"authMethod": "none", "headers": `{"authorization": "Token t"}`}, []string{}},
		{"bearer", kumaimporttest.Row{"auth_method": "bearer", "bearer_token": "t0ken"},
			map[string]any{"authMethod": "none", "headers": header("Bearer t0ken")}, []string{changedNote("auth_method", "bearer", "header")}},
		{"ntlm", kumaimporttest.Row{"auth_method": "ntlm", "basic_auth_user": "u", "basic_auth_pass": "p", "auth_domain": "CORP",
			"auth_workstation": "PC1"},
			map[string]any{"authMethod": "ntlm", "headers": "", "basic_auth_user": "u", "basic_auth_pass": "p", "authDomain": "CORP",
				"authWorkstation": "PC1"}, []string{}},
		{"ntlm with the domain in the user", kumaimporttest.Row{"auth_method": "ntlm", "basic_auth_user": `CORP\u`, "basic_auth_pass": "p"},
			map[string]any{"authMethod": "ntlm", "headers": "", "basic_auth_user": "u", "basic_auth_pass": "p", "authDomain": "CORP",
				"authWorkstation": "WORKSTATION"}, []string{changedNote("auth_workstation", "", "WORKSTATION")}},
		{"ntlm with no domain", kumaimporttest.Row{"auth_method": "ntlm", "basic_auth_user": "u", "basic_auth_pass": "p",
			"auth_workstation": "PC1"},
			map[string]any{"authMethod": "ntlm", "headers": "", "basic_auth_user": "u", "basic_auth_pass": "p", "authDomain": ".",
				"authWorkstation": "PC1"}, []string{changedNote("auth_domain", "", ".")}},
		{"oauth2", kumaimporttest.Row{"auth_method": "oauth2-cc", "oauth_token_url": "https://id.example.com/token",
			"oauth_client_id": "id", "oauth_client_secret": "s", "oauth_scopes": "read", "oauth_auth_method": nil, "oauth_audience": "api"},
			map[string]any{"authMethod": "oauth2-cc", "headers": "", "oauth_auth_method": "client_secret_basic",
				"oauth_token_url": "https://id.example.com/token", "oauth_client_id": "id", "oauth_client_secret": "s", "oauth_scopes": "read"},
			[]string{droppedNote("oauth_audience", "")}},
		{"mtls", kumaimporttest.Row{"auth_method": "mtls", "tls_cert": certificate, "tls_key": key, "tls_ca": ca},
			map[string]any{"authMethod": "mtls", "headers": "", "tlsCert": certificate, "tlsKey": key, "tlsCa": ca}, []string{}},
		{"mtls with only a CA", kumaimporttest.Row{"auth_method": "mtls", "tls_ca": ca},
			map[string]any{"authMethod": "none", "headers": ""}, []string{droppedNote("tls_ca", "")}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			config, notes := configOf(t, httpRow(tc.row))

			assert.Equal(t, tc.want, picked(config, keys...))
			assert.Equal(t, tc.notes, notes)
		})
	}
}

func TestMonitor_Keyword(t *testing.T) {
	config, notes := configOf(t, kumaRow("keyword", kumaimporttest.Row{"url": "https://example.com", "keyword": "error", "invert_keyword": 1}))

	assert.Equal(t, map[string]any{"keyword": "error", "invert_keyword": true, "keyword_is_regex": false},
		picked(config, "keyword", "invert_keyword", "keyword_is_regex"))
	assert.Empty(t, notes)
}

// Kuma reads the value with JSONata, Peekaping with a gjson path
func TestMonitor_JSONQuery(t *testing.T) {
	row := func(more kumaimporttest.Row) kumaimporttest.Row {
		r := kumaRow("json-query", kumaimporttest.Row{"url": "https://example.com", "expected_value": "5"})
		for column, value := range more {
			r[column] = value
		}
		return r
	}
	for _, tc := range []struct{ path, operator, query, condition, expected string }{
		{"$", "==", "", "==", "5"},
		{"", "!=", "", "!=", "5"},
		{"$", ">", "@this", ">", "5"},
		{"status", "<=", "status", "<=", "5"},
		{"$.data.items[0].state", "<", "data.items.0.state", "<", "5"},
		{"$[1].a", ">=", "1.a", ">=", "5"},
		{"a.`b c.d`", "==", `a.b\ c\.d`, "==", "5"},
	} {
		config, notes := configOf(t, row(kumaimporttest.Row{"json_path": tc.path, "json_path_operator": tc.operator}))

		assert.Equal(t, []any{tc.query, tc.condition, tc.expected},
			[]any{config["json_query"], config["json_condition"], config["expected_value"]}, "%s %s", tc.path, tc.operator)
		assert.Empty(t, notes, tc.path)
	}

	config, notes := configOf(t, row(kumaimporttest.Row{"json_path": "msg", "json_path_operator": "contains", "expected_value": "a.b"}))
	assert.Equal(t, []any{"=~", `a\.b`}, []any{config["json_condition"], config["expected_value"]})
	assert.Equal(t, []string{changedNote("json_path_operator", "contains", "=~")}, notes)

	config, notes = configOf(t, row(kumaimporttest.Row{"json_path_operator": nil}))
	assert.Equal(t, "==", config["json_condition"])
	assert.Equal(t, []string{changedNote("json_path_operator", "", "==")}, notes)

	for _, path := range []string{"$count(items)", "items[state='up']", "a & b", "a.*", "**.a", "a[-1]", "true", "a..b", "a.", "`a", "a[x]"} {
		note := leftOut(t, row(kumaimporttest.Row{"json_path": path}))
		assert.Equal(t, NoteSkippedInvalid, note.Kind, path)
		assert.Contains(t, note.Reason, "json_path", path)
	}
}
