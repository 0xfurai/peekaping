package kumaimport

import (
	"cmp"
	"encoding/json"
	"net/url"
	"regexp"
	"strings"
)

// unreadableConnection says nothing of the string, which holds a password
const unreadableConnection = "database_connection_string can't be read"

var percentEscape = regexp.MustCompile(`%[0-9A-Fa-f]{2}`)

// unescaped decodes the escapes that are ones, and leaves any other %
func unescaped(text string) string {
	return percentEscape.ReplaceAllStringFunc(text, func(escape string) string {
		decoded, _ := url.PathUnescape(escape)
		return decoded
	})
}

// databaseURL reads a connection string that is a URL as leniently as Kuma's drivers: the user and
// password may hold what url.Parse refuses. It gives no error, since url.Parse's quotes the string.
func databaseURL(text string) (*url.URL, bool) {
	scheme, rest, found := strings.Cut(strings.TrimSpace(text), "://")
	if !found {
		return nil, false
	}
	authority, tail := rest, ""
	if end := strings.IndexAny(rest, "/?#"); end >= 0 {
		authority, tail = rest[:end], rest[end:]
	}
	at := strings.LastIndex(authority, "@")
	u, err := url.Parse(scheme + "://" + authority[at+1:] + tail)
	if err != nil || u.Hostname() == "" {
		return nil, false
	}
	if at >= 0 {
		user, password, hasPassword := strings.Cut(authority[:at], ":")
		u.User = url.User(unescaped(user))
		if hasPassword {
			u.User = url.UserPassword(unescaped(user), unescaped(password))
		}
	}
	return u, true
}

func userName(u *url.URL) string {
	if u.User == nil {
		return ""
	}
	return u.User.Username()
}

// query is the statement of a database monitor, "" for the check's own
func (b *monitorBuild) query() string {
	if query := b.r.text("database_query"); strings.TrimSpace(query) != "" {
		return query
	}
	return ""
}

// mysqlConfig writes the URL Peekaping reads. Kuma takes a password in radius_password over the
// URL's, and needs no database.
func mysqlConfig(b *monitorBuild) {
	u, ok := databaseURL(b.r.text("database_connection_string"))
	if !ok {
		b.fail(unreadableConnection)
		return
	}
	u.Scheme, u.Fragment = "mysql", ""
	if password := b.r.text("radius_password"); password != "" {
		u.User = url.UserPassword(userName(u), password)
	}
	if strings.Trim(u.Path, "/") == "" {
		u.Path = "/information_schema"
	}
	b.mysqlParameters(u)
	b.config["connection_string"], b.config["query"] = u.String(), b.query()
	b.hasConditions()
}

// mysqlParameters keeps the parameters that mean the same to Peekaping's driver as to Kuma's
func (b *monitorBuild) mysqlParameters(u *url.URL) {
	kept, others := url.Values{}, false
	for name, values := range u.Query() {
		switch name {
		case "charset":
			kept[name] = values
		case "ssl":
			if tls := mysqlTLS(values[0]); tls != "" {
				kept.Set("tls", tls)
			}
		default:
			others = true
		}
	}
	if others {
		b.dropped("database_connection_string", "")
	}
	u.RawQuery = kept.Encode()
}

// mysqlTLS is the tls parameter for Kuma's ssl, "" for none
func mysqlTLS(ssl string) string {
	if ssl == "" || ssl == "false" || ssl == "0" {
		return ""
	}
	var options struct{ RejectUnauthorized *bool }
	if json.Unmarshal([]byte(ssl), &options) == nil && options.RejectUnauthorized != nil && !*options.RejectUnauthorized {
		return "skip-verify"
	}
	return "true"
}

func postgresConfig(b *monitorBuild) {
	u, ok := databaseURL(b.r.text("database_connection_string"))
	if !ok || (u.Scheme != "postgres" && u.Scheme != "postgresql") {
		b.fail(unreadableConnection)
		return
	}
	// without a database the server takes the one named as the user
	if strings.Trim(u.Path, "/") == "" {
		u.Path = "/" + userName(u)
	}
	b.postgresParameters(u)
	b.config["database_connection_string"], b.config["database_query"] = u.String(), b.query()
}

// postgresParameters keeps sslmode, the one parameter Peekaping reads, set to what Kuma's driver
// does with it
func (b *monitorBuild) postgresParameters(u *url.URL) {
	parameters := u.Query()
	written := strings.ToLower(parameters.Get("sslmode"))
	mode := postgresTLS(parameters)
	if mode != written {
		b.changed("sslmode", written, mode)
	}
	parameters.Del("sslmode")
	parameters.Del("ssl")
	if len(parameters) > 0 {
		b.dropped("database_connection_string", "")
	}
	u.RawQuery = ""
	if mode != "" {
		u.RawQuery = url.Values{"sslmode": {mode}}.Encode()
	}
}

// postgresTLS is the sslmode that does what Kuma's driver does: it checks the certificate in every
// mode but disable and no-verify. A CA in a file stays behind, so with one Peekaping can't check.
func postgresTLS(parameters url.Values) string {
	mode, ssl := strings.ToLower(parameters.Get("sslmode")), parameters.Get("ssl")
	files := parameters.Has("sslrootcert") || parameters.Has("sslcert") || parameters.Has("sslkey")
	switch {
	case mode == "disable":
		return mode
	case mode == "no-verify":
		return "require"
	case mode == "" && ssl != "true" && ssl != "1" && !files:
		return ""
	case parameters.Has("sslrootcert"):
		return "require"
	}
	return "verify-full"
}

// mongoConfig maps the command and the value looked for in its reply
func mongoConfig(b *monitorBuild) {
	b.config["connectionString"] = mongoConnection(b.r.text("database_connection_string"))
	b.config["command"] = cmp.Or(strings.TrimSpace(b.query()), `{"ping": 1}`)
	steps, ok := jsonataSteps(b.r.text("json_path"))
	path, named := fieldPath(steps)
	if !ok || !named {
		b.fail(unreadablePath)
		return
	}
	expected := b.r.text("expected_value")
	// Kuma is Down on a value such as false or 0, and Peekaping only on a missing one
	if len(steps) > 0 && expected == "" {
		b.changed("json_path", "truthy", "exists")
	}
	b.config["jsonPath"], b.config["expectedValue"] = path, expected
}

// mongoConnection adds what Peekaping needs to do as Kuma: a database, which is test without one,
// and authSource, which Kuma's driver takes from the database and Peekaping takes to be admin
func mongoConnection(text string) string {
	scheme, rest, found := strings.Cut(text, "://")
	end := strings.IndexAny(rest, "/?")
	if end < 0 {
		end = len(rest)
	}
	path, query, _ := strings.Cut(rest[end:], "?")
	database := strings.TrimPrefix(path, "/")
	switch {
	case !found:
		return text
	case database == "":
		path = "/test"
	case scheme == "mongodb" && strings.Contains(rest[:end], "@") && !namesAuth(query):
		query = strings.TrimPrefix(query+"&authSource="+database, "&")
	}
	if query != "" {
		path += "?" + query
	}
	return scheme + "://" + rest[:end] + path
}

func namesAuth(query string) bool {
	for _, option := range strings.Split(query, "&") {
		name, _, _ := strings.Cut(option, "=")
		if strings.EqualFold(name, "authSource") || strings.EqualFold(name, "authMechanism") {
			return true
		}
	}
	return false
}

func redisConfig(b *monitorBuild) {
	u, ok := databaseURL(b.r.text("database_connection_string"))
	if !ok {
		b.fail(unreadableConnection)
		return
	}
	// Peekaping's check takes no parameters
	if u.RawQuery != "" || u.Fragment != "" {
		b.dropped("database_connection_string", "")
		u.RawQuery, u.Fragment = "", ""
	}
	b.config["databaseConnectionString"], b.config["ignoreTls"] = u.String(), b.r.flag("ignore_tls")
}
