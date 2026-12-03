package config

import (
	"net/url"
	"testing"

	"github.com/go-sql-driver/mysql"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// the values a credential may hold that a connection string treats as syntax
var awkwardCredentials = []struct{ name, user, pass string }{
	{"at sign", "us@er", "p@ss"},
	{"colon", "us:er", "p:ss"},
	{"slash", "us/er", "p/ss"},
	{"hash", "us#er", "p#ss"},
	{"question mark", "us?er", "p?ss"},
	{"percent", "us%er", "p%40ss"},
	{"space", "us er", "p ss"},
	{"non-ASCII", "usér", "pässwörd-日本"},
	{"all together", "u@:/#?% é", "p@ss:w/rd#1? %é"},
}

func dsnOf(t *testing.T, c DBConnection, searchPath string) string {
	t.Helper()
	dsn, err := PostgresDSN(c, searchPath)
	require.NoError(t, err)
	return dsn
}

// pgdriver.WithDSN panics on a connection string it can't parse, with the string in the
// message. The password must stay out of what an operator sees.
func TestPostgresConnector_RefusesWhatItCantParseWithoutThePassword(t *testing.T) {
	for _, tc := range []struct {
		name string
		conn DBConnection
		want string
	}{
		{"port with a sign", DBConnection{Host: "db", Port: "+5432", Name: "n", User: "u", Pass: "sEcReT"}, "DB_HOST or DB_PORT"},
		{"host with a space", DBConnection{Host: "d b", Port: "5432", Name: "n", User: "u", Pass: "sEcReT"}, "DB_HOST or DB_PORT"},
		{"URI with a bad port", DBConnection{URI: "postgres://u:sEcReT@db:+5432/n"}, "DB_URI"},
		{"URI with another scheme", DBConnection{URI: "mysql://u:sEcReT@db/n"}, "DB_URI"},
		{"URI that pgdriver refuses", DBConnection{URI: "postgres://u:sEcReT@db/n?connect_timeout=x"}, "DB_URI"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var connector any
			var err error
			require.NotPanics(t, func() { connector, err = PostgresConnector(tc.conn, "public") })

			require.Error(t, err)
			assert.Nil(t, connector)
			assert.Contains(t, err.Error(), tc.want)
			assert.NotContains(t, err.Error(), "sEcReT")
		})
	}
}

func TestPostgresConnector_BuildsAConnectorFromAwkwardCredentials(t *testing.T) {
	connector, err := PostgresConnector(DBConnection{Host: "db", Port: "5432", Name: "n", User: "u@:/", Pass: "p@ss:w/rd#1?"}, "public")

	require.NoError(t, err)
	assert.NotNil(t, connector)
}

func TestPostgresDSN_RoundTripsAwkwardCredentials(t *testing.T) {
	for _, tc := range awkwardCredentials {
		t.Run(tc.name, func(t *testing.T) {
			dsn := dsnOf(t, DBConnection{
				Host: "db.example", Port: "5433", Name: "peek/aping?x", User: tc.user, Pass: tc.pass, SSLMode: "require",
			}, "public")

			u, err := url.Parse(dsn)
			require.NoError(t, err)
			pass, hasPass := u.User.Password()
			assert.Equal(t, tc.user, u.User.Username())
			assert.True(t, hasPass)
			assert.Equal(t, tc.pass, pass)
			assert.Equal(t, "db.example", u.Hostname())
			assert.Equal(t, "5433", u.Port())
			assert.Equal(t, "/peek/aping?x", u.Path)
			assert.Equal(t, url.Values{"sslmode": {"require"}, "search_path": {"public"}}, u.Query())
		})
	}
}

func TestPostgresDSN_PlainValuesGiveTheStringOfBefore(t *testing.T) {
	c := DBConnection{Host: "db", Port: "5432", Name: "peekaping", User: "peekaping", Pass: "secret", SSLMode: "disable"}

	assert.Equal(t, "postgres://peekaping:secret@db:5432/peekaping?sslmode=disable", dsnOf(t, c, ""))
	assert.Equal(t, "postgres://peekaping:secret@db:5432/peekaping?sslmode=disable&search_path=public", dsnOf(t, c, "public"))
}

func TestPostgresDSN_AnEmptySSLModeIsDisable(t *testing.T) {
	c := DBConnection{Host: "db", Port: "5432", Name: "peekaping", User: "u", Pass: "p"}

	assert.Equal(t, "postgres://u:p@db:5432/peekaping?sslmode=disable", dsnOf(t, c, ""))
}

func TestPostgresDSN_BracketsAnIPv6Host(t *testing.T) {
	dsn := dsnOf(t, DBConnection{Host: "::1", Port: "5432", Name: "peekaping", User: "u", Pass: "p", SSLMode: "disable"}, "")

	u, err := url.Parse(dsn)
	require.NoError(t, err)
	assert.Equal(t, "::1", u.Hostname())
	assert.Equal(t, "5432", u.Port())
}

func TestPostgresDSN_UsesTheURIAsItIs(t *testing.T) {
	uri := "postgres://user:p%40ss@db.example/peekaping?sslmode=require"
	c := DBConnection{URI: uri, Host: "ignored", Port: "1", Name: "ignored", User: "ignored", Pass: "ignored"}

	assert.Equal(t, uri, dsnOf(t, c, "public"))
}

func TestMySQLConfig_KeepsAwkwardCredentials(t *testing.T) {
	for _, tc := range awkwardCredentials {
		t.Run(tc.name, func(t *testing.T) {
			cfg, err := MySQLConfig(DBConnection{Host: "db.example", Port: "3307", Name: "peek/aping?x", User: tc.user, Pass: tc.pass})

			require.NoError(t, err)
			assert.Equal(t, tc.user, cfg.User)
			assert.Equal(t, tc.pass, cfg.Passwd)
			assert.Equal(t, "tcp", cfg.Net)
			assert.Equal(t, "db.example:3307", cfg.Addr)
			assert.Equal(t, "peek/aping?x", cfg.DBName)
			assert.True(t, cfg.ParseTime)
		})
	}
}

// The driver's DSN has no escaping, so a ':' in the user name can't be written in one. That is
// why the server connects with the Config itself, not with its DSN.
func TestMySQLConfig_FormatsADSNTheDriverParsesBack(t *testing.T) {
	for _, tc := range awkwardCredentials {
		if tc.name == "colon" || tc.name == "all together" {
			continue
		}
		t.Run(tc.name, func(t *testing.T) {
			cfg, err := MySQLConfig(DBConnection{Host: "db.example", Port: "3307", Name: "peek/aping?x", User: tc.user, Pass: tc.pass})
			require.NoError(t, err)

			back, err := mysql.ParseDSN(cfg.FormatDSN())

			require.NoError(t, err)
			assert.Equal(t, tc.user, back.User)
			assert.Equal(t, tc.pass, back.Passwd)
			assert.Equal(t, "db.example:3307", back.Addr)
			assert.Equal(t, "peek/aping?x", back.DBName)
			assert.True(t, back.ParseTime)
		})
	}
}

func TestMySQLConfig_PlainValuesGiveTheDSNOfBefore(t *testing.T) {
	cfg, err := MySQLConfig(DBConnection{Host: "db", Port: "3306", Name: "peekaping", User: "peekaping", Pass: "secret"})

	require.NoError(t, err)
	assert.Equal(t, "peekaping:secret@tcp(db:3306)/peekaping?parseTime=true", cfg.FormatDSN())
}

func TestMySQLConfig_BracketsAnIPv6Host(t *testing.T) {
	cfg, err := MySQLConfig(DBConnection{Host: "::1", Port: "3306", Name: "peekaping", User: "u", Pass: "p"})

	require.NoError(t, err)
	assert.Equal(t, "[::1]:3306", cfg.Addr)
}

func TestMySQLConfig_UsesTheURIAsItIs(t *testing.T) {
	cfg, err := MySQLConfig(DBConnection{URI: "us%40er:p%40ss@tcp(db.example:3306)/peekaping?parseTime=true&tls=skip-verify", User: "ignored"})

	require.NoError(t, err)
	assert.Equal(t, "us%40er", cfg.User, "the DSN has no escaping, so a percent sign is the user's own")
	assert.Equal(t, "p%40ss", cfg.Passwd)
	assert.Equal(t, "db.example:3306", cfg.Addr)
	assert.Equal(t, "skip-verify", cfg.TLSConfig)
}

func TestMySQLConfig_RefusesAURIThatDoesNotParse(t *testing.T) {
	_, err := MySQLConfig(DBConnection{URI: "no-slash-here"})

	assert.Error(t, err)
}

// DB_HOST=[::1] is the form that worked when the string was built with Sprintf
func TestPostgresDSN_AcceptsABracketedIPv6Host(t *testing.T) {
	for _, host := range []string{"::1", "[::1]"} {
		t.Run(host, func(t *testing.T) {
			dsn := dsnOf(t, DBConnection{Host: host, Port: "5432", Name: "peekaping", User: "u", Pass: "p", SSLMode: "disable"}, "")

			assert.Equal(t, "postgres://u:p@[::1]:5432/peekaping?sslmode=disable", dsn)
		})
	}
}

func TestMySQLConfig_AcceptsABracketedIPv6Host(t *testing.T) {
	for _, host := range []string{"::1", "[::1]"} {
		t.Run(host, func(t *testing.T) {
			cfg, err := MySQLConfig(DBConnection{Host: host, Port: "3306", Name: "peekaping", User: "u", Pass: "p"})

			require.NoError(t, err)
			assert.Equal(t, "[::1]:3306", cfg.Addr)
		})
	}
}

func TestConfig_DBConnectionCarriesTheDatabaseSettings(t *testing.T) {
	want := DBConnection{Host: "h", Port: "1", Name: "n", User: "u", Pass: "p", SSLMode: "require", URI: "x"}

	assert.Equal(t, want, (&Config{DBHost: "h", DBPort: "1", DBName: "n", DBUser: "u", DBPass: "p", DBSSLMode: "require", DBUri: "x"}).DBConnection())
	assert.Equal(t, want, (&DBConfig{DBHost: "h", DBPort: "1", DBName: "n", DBUser: "u", DBPass: "p", DBSSLMode: "require", DBUri: "x"}).DBConnection())
}
