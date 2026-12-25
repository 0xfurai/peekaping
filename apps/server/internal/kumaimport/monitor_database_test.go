package kumaimport

import (
	"strings"
	"testing"

	"peekaping/internal/kumaimport/kumaimporttest"

	"github.com/stretchr/testify/assert"
)

func connection(value string) kumaimporttest.Row {
	return kumaimporttest.Row{"database_connection_string": value}
}

func TestMonitor_MySQL(t *testing.T) {
	want := func(value string) map[string]any { return map[string]any{"connection_string": value} }
	runSettingCases(t, "mysql", []settingCase{
		{"a password of its own wins", kumaimporttest.Row{"radius_password": "other"}, want("mysql://app:other@db.example.com:3306/shop"),
			[]string{}},
		{"no database, another scheme", connection("mariadb://app:secret@db.example.com"),
			want("mysql://app:secret@db.example.com/information_schema"), []string{}},
		{"a password with spaces and signs", connection("mysql://app:p a%ss@db.example.com/shop"),
			want("mysql://app:p%20a%25ss@db.example.com/shop"), []string{}},
		{"TLS", connection(`mysql://app:secret@db.example.com/shop?ssl={"rejectUnauthorized":true}&charset=utf8mb4`),
			want("mysql://app:secret@db.example.com/shop?charset=utf8mb4&tls=true"), []string{}},
		{"TLS without checking", connection(`mysql://app:secret@db.example.com/shop?ssl={"rejectUnauthorized":false}`),
			want("mysql://app:secret@db.example.com/shop?tls=skip-verify"), []string{}},
		{"a parameter with no place", connection("mysql://app:secret@db.example.com/shop?tls=true&timezone=Z"),
			want("mysql://app:secret@db.example.com/shop"), []string{droppedNote("database_connection_string", "")}},
		{"a query", kumaimporttest.Row{"database_query": "SELECT 2"}, map[string]any{"query": "SELECT 2"}, []string{}},
		{"conditions", kumaimporttest.Row{"conditions": `[{"type":"expression"}]`}, map[string]any{"query": ""},
			[]string{droppedNote("conditions", "")}},
	})
	runInvalidCases(t, "mysql", []invalidCase{
		{"no scheme", "database_connection_string", connection("app:hunter2@db.example.com/shop")},
		{"a port that is none", "database_connection_string", connection("mysql://app:hunter2@db.example.com:abc/shop")},
		{"no host", "database_connection_string", connection("mysql://app:hunter2@/shop")},
		{"a statement that writes", "query", kumaimporttest.Row{"database_query": "DELETE FROM t"}},
	})
}

func TestMonitor_Postgres(t *testing.T) {
	want := func(value string) map[string]any { return map[string]any{"database_connection_string": value} }
	const base = "postgres://app:secret@db.example.com/shop"
	runSettingCases(t, "postgres", []settingCase{
		{"no database is the user's", connection("postgresql://app:secret@db.example.com"),
			want("postgresql://app:secret@db.example.com/app"), []string{}},
		{"TLS that Kuma checks", connection(base + "?sslmode=require"), want(base + "?sslmode=verify-full"),
			[]string{changedNote("sslmode", "require", "verify-full")}},
		{"ssl=true", connection(base + "?ssl=true"), want(base + "?sslmode=verify-full"),
			[]string{changedNote("sslmode", "", "verify-full")}},
		{"TLS without checking", connection(base + "?sslmode=no-verify"), want(base + "?sslmode=require"),
			[]string{changedNote("sslmode", "no-verify", "require")}},
		{"a CA of its own", connection(base + "?sslmode=verify-full&sslrootcert=/ca.pem"), want(base + "?sslmode=require"),
			[]string{changedNote("sslmode", "verify-full", "require"), droppedNote("database_connection_string", "")}},
		{"disabled", connection(base + "?sslmode=disable"), want(base + "?sslmode=disable"), []string{}},
		{"another parameter", connection(base + "?application_name=kuma"), want(base),
			[]string{droppedNote("database_connection_string", "")}},
		{"a blank query", kumaimporttest.Row{"database_query": "  "}, map[string]any{"database_query": ""}, []string{}},
	})
	runInvalidCases(t, "postgres", []invalidCase{
		{"a socket", "database_connection_string", connection("socket://app:hunter2@/var/run?db=shop")},
		{"a bad escape", "database_connection_string", connection("postgres://app:hunter2@db.example.com/%zz")},
	})
}

func TestMonitor_SQLServer(t *testing.T) {
	want := func(value string) map[string]any { return map[string]any{"database_connection_string": value} }
	const start, checked = "Server=db,1433;Database=shop;User Id=sa;Password=secret", ";Encrypt=true;TrustServerCertificate=false"
	runSettingCases(t, "sqlserver", []settingCase{
		{"yes and no", connection(start + ";Encrypt=Yes;TrustServerCertificate=Yes"),
			want(start + ";Encrypt=true;TrustServerCertificate=true"), []string{}},
		{"the defaults of Kuma's driver", connection(start + ";"), want(start + checked), []string{}},
		{"other names and another order", connection("Initial Catalog=shop;Data Source=db, 1433;PWD=secret;UID=sa"),
			want(start + checked), []string{}},
		{"a password with a semicolon", connection("Server=db,1433;Database=shop;User Id=sa;Password={se;cr}}et}"),
			want("Server=db,1433;Database=shop;User Id=sa;Password={se;cr}}et}" + checked), []string{}},
		{"a quoted password", connection(`Server=db,1433;Database=shop;User Id=sa;Password="se;cret"`),
			want("Server=db,1433;Database=shop;User Id=sa;Password={se;cret}" + checked), []string{}},
		{"no database", connection("Server=db,1433;User Id=sa;Password=secret"),
			want("Server=db,1433;Database=master;User Id=sa;Password=secret" + checked), []string{changedNote("database", "", "master")}},
		{"a URL", connection("mssql://sa:secret@db:1433/shop"), want(start + checked), []string{}},
		{"a value that is none", connection(start + ";Connection Timeout=soon"), want(start + checked),
			[]string{droppedNote("database_connection_string", "")}},
	})
	runInvalidCases(t, "sqlserver", []invalidCase{
		{"a URL that can't be read", "database_connection_string", connection("sqlserver://sa:hunter2@db:abc")},
		{"no user", "User Id", connection("Server=db;Database=shop;Trusted_Connection=true")},
		{"braces without end", "too long", connection("Server=db;Password=hunter2" + strings.Repeat(";a={", 10000))},
	})
}

func TestMonitor_MongoDB(t *testing.T) {
	want := func(value string) map[string]any { return map[string]any{"connectionString": value} }
	runSettingCases(t, "mongodb", []settingCase{
		{"no database", connection("mongodb://app:secret@db.example.com"), want("mongodb://app:secret@db.example.com/test"), []string{}},
		{"no database, with options", connection("mongodb://a:27017,b:27017?replicaSet=rs"),
			want("mongodb://a:27017,b:27017/test?replicaSet=rs"), []string{}},
		{"its own authSource", connection("mongodb://app:secret@db/shop?authSource=admin"),
			want("mongodb://app:secret@db/shop?authSource=admin"), []string{}},
		{"another option", connection("mongodb://app:secret@db/shop?tls=true"),
			want("mongodb://app:secret@db/shop?tls=true&authSource=shop"), []string{}},
		{"an SRV name", connection("mongodb+srv://app:secret@db.example.com/shop"),
			want("mongodb+srv://app:secret@db.example.com/shop"), []string{}},
		{"command, path and value", kumaimporttest.Row{"database_query": `{"dbStats": 1}`, "json_path": "raw.files", "expected_value": "3"},
			map[string]any{"command": `{"dbStats": 1}`, "jsonPath": "$.raw.files", "expectedValue": "3"}, []string{}},
		{"a value Kuma wanted truthy", kumaimporttest.Row{"json_path": "ismaster"}, map[string]any{"jsonPath": "$.ismaster"},
			[]string{changedNote("json_path", "truthy", "exists")}},
	})
	runInvalidCases(t, "mongodb", []invalidCase{
		{"an index", "json_path", kumaimporttest.Row{"json_path": "a[0]"}},
		{"an expression", "json_path", kumaimporttest.Row{"json_path": "$count(a)"}},
		{"not MongoDB", "mongodb", connection("http://app:hunter2@db/shop")},
	})
}

func TestMonitor_Redis(t *testing.T) {
	want := func(value string) map[string]any { return map[string]any{"databaseConnectionString": value} }
	runSettingCases(t, "redis", []settingCase{
		{"TLS without checking", kumaimporttest.Row{"ignore_tls": 1, "database_connection_string": "rediss://:secret@cache:6380/2"},
			map[string]any{"ignoreTls": true, "databaseConnectionString": "rediss://:secret@cache:6380/2"}, []string{}},
		{"a password with a colon", connection("redis://u:a:b@cache"), want("redis://u:a%3Ab@cache"), []string{}},
		{"a parameter", connection("redis://cache?family=6"), want("redis://cache"),
			[]string{droppedNote("database_connection_string", "")}},
	})
	runInvalidCases(t, "redis", []invalidCase{
		{"a port that is none", "database_connection_string", connection("redis://u:hunter2@cache:abc")},
		{"no scheme", "database_connection_string", connection("u:hunter2@cache:6379")},
	})
	note := leftOut(t, typed(t, "redis", connection("redis://u:hunter2%40@cache")))
	assert.NotContains(t, note.Reason, "hunter2")
}
