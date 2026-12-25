package kumaimport

import (
	"maps"
	"slices"
	"strconv"
	"strings"
)

// maxConnectionString is far above any real connection string. Reading the braces of one takes time
// that grows with the square of its length.
const maxConnectionString = 16 << 10

// sqlServerConfig writes the connection string in the one order Peekaping takes, with the values
// its driver reads the way Kuma's does
func sqlServerConfig(b *monitorBuild) {
	text := strings.TrimSpace(b.r.text("database_connection_string"))
	if len(text) > maxConnectionString {
		b.fail("database_connection_string is too long")
		return
	}
	pairs := adoPairs(text)
	if lower := strings.ToLower(text); strings.HasPrefix(lower, "mssql://") || strings.HasPrefix(lower, "sqlserver://") {
		var ok bool
		if pairs, ok = b.sqlServerURL(text); !ok {
			b.fail(unreadableConnection)
			return
		}
	}
	b.config["database_connection_string"] = b.sqlServerString(pairs)
	b.config["database_query"] = b.query()
	b.hasConditions()
}

type adoPair struct{ key, value string }

// sqlServerURL are the parameters of a connection string that is a URL
func (b *monitorBuild) sqlServerURL(text string) ([]adoPair, bool) {
	u, ok := databaseURL(text)
	if !ok {
		return nil, false
	}
	server := u.Hostname()
	if u.Port() != "" {
		server += "," + u.Port()
	}
	password := ""
	if u.User != nil {
		password, _ = u.User.Password()
	}
	pairs := []adoPair{{"Server", server}, {"User Id", userName(u)}, {"Password", password}}
	if database := strings.Trim(u.Path, "/"); database != "" {
		pairs = append(pairs, adoPair{"Database", database})
	}
	parameters := u.Query()
	for _, name := range slices.Sorted(maps.Keys(parameters)) {
		pairs = append(pairs, adoPair{sqlServerKey(name), parameters.Get(name)})
	}
	return pairs, true
}

// sqlServerKeys are the names of the parameters that Peekaping checks, by the other names Kuma's
// driver knows them by
var sqlServerKeys = map[string]string{
	"server": "Server", "data source": "Server", "address": "Server", "addr": "Server", "network address": "Server",
	"database": "Database", "initial catalog": "Database",
	"user id": "User Id", "uid": "User Id", "user": "User Id",
	"password": "Password", "pwd": "Password",
	"encrypt": "Encrypt", "trustservercertificate": "TrustServerCertificate", "trust server certificate": "TrustServerCertificate",
	"connection timeout": "Connection Timeout", "connect timeout": "Connection Timeout", "timeout": "Connection Timeout",
}

func sqlServerKey(name string) string {
	if key, ok := sqlServerKeys[strings.ToLower(name)]; ok {
		return key
	}
	return name
}

// adoPairs splits a Server=...;Database=... string. A value in braces or quotes may hold a ";".
func adoPairs(text string) []adoPair {
	var pairs []adoPair
	for text != "" {
		end := strings.IndexAny(text, "=;")
		if end < 0 {
			break
		}
		if text[end] == ';' {
			text = text[end+1:]
			continue
		}
		key := strings.TrimSpace(text[:end])
		var value string
		value, text = adoValue(text[end+1:])
		if key != "" {
			pairs = append(pairs, adoPair{sqlServerKey(key), value})
		}
	}
	return pairs
}

// adoValue reads the value at the start of text, and gives what follows its ";"
func adoValue(text string) (value, rest string) {
	if value, rest, ok := enclosedValue(strings.TrimLeft(text, " \t")); ok {
		return value, rest
	}
	value, rest, _ = strings.Cut(text, ";")
	return strings.TrimSpace(value), rest
}

// enclosures are the closing characters of the values that may hold a ";"
var enclosures = map[byte]byte{'{': '}', '"': '"', '\'': '\''}

// enclosedValue reads a value in braces or quotes, in which the closing one is written twice
func enclosedValue(text string) (value, rest string, ok bool) {
	if text == "" || enclosures[text[0]] == 0 {
		return "", "", false
	}
	end := enclosures[text[0]]
	var b strings.Builder
	for i := 1; i < len(text); i++ {
		if text[i] != end {
			b.WriteByte(text[i])
			continue
		}
		if i+1 < len(text) && text[i+1] == end {
			b.WriteByte(end)
			i++
			continue
		}
		after := strings.TrimLeft(text[i+1:], " \t")
		if after != "" && after[0] != ';' {
			break
		}
		return b.String(), strings.TrimPrefix(after, ";"), true
	}
	return "", "", false
}

// sqlServerFirst are the parameters Peekaping wants first, in this order
var sqlServerFirst = []string{"Server", "Database", "User Id", "Password"}

// sqlServerString writes the parameters. Kuma's driver encrypts and checks the certificate unless
// the string says otherwise, and Peekaping's doesn't, so both are written.
func (b *monitorBuild) sqlServerString(pairs []adoPair) string {
	first := map[string]string{}
	var others []adoPair
	dropped := false
	for _, pair := range pairs {
		if slices.Contains(sqlServerFirst, pair.key) {
			first[pair.key] = pair.value
		} else if value, ok := sqlServerValue(pair); ok {
			others = append(others, adoPair{pair.key, value})
		} else {
			dropped = true
		}
	}
	if dropped {
		b.dropped("database_connection_string", "")
	}
	if first["Database"] == "" {
		first["Database"] = "master"
		b.changed("database", "", "master")
	}
	first["Server"] = serverAndPort(first["Server"])
	written := []string{}
	for _, key := range sqlServerFirst {
		written = append(written, key+"="+braced(first[key]))
	}
	for _, pair := range withDefaults(others) {
		written = append(written, pair.key+"="+braced(pair.value))
	}
	return strings.Join(written, ";")
}

// serverAndPort cuts the spaces around the comma before the port
func serverAndPort(server string) string {
	host, port, found := strings.Cut(server, ",")
	if !found {
		return server
	}
	return strings.TrimSpace(host) + "," + strings.TrimSpace(port)
}

func withDefaults(pairs []adoPair) []adoPair {
	for _, standard := range []adoPair{{"Encrypt", "true"}, {"TrustServerCertificate", "false"}} {
		if !slices.ContainsFunc(pairs, func(p adoPair) bool { return p.key == standard.key }) {
			pairs = append(pairs, standard)
		}
	}
	return pairs
}

// adoBooleans are the words for yes and no. Peekaping's driver knows true and false.
var adoBooleans = map[string]string{
	"true": "true", "yes": "true", "mandatory": "true", "strict": "true",
	"false": "false", "no": "false", "optional": "false", "disable": "false",
}

// sqlServerValue is a value as Peekaping takes it, and false for one it wouldn't
func sqlServerValue(pair adoPair) (string, bool) {
	switch pair.key {
	case "Encrypt", "TrustServerCertificate":
		value, ok := adoBooleans[strings.ToLower(pair.value)]
		return value, ok
	case "Connection Timeout":
		seconds, err := strconv.Atoi(pair.value)
		return pair.value, err == nil && seconds >= 0
	}
	return pair.value, true
}

// braced puts a value in braces when it would be read as something else without them
func braced(value string) string {
	if !strings.Contains(value, ";") && value == strings.TrimSpace(value) && (value == "" || enclosures[value[0]] == 0) {
		return value
	}
	return "{" + strings.ReplaceAll(value, "}", "}}") + "}"
}
