// Package kumaimporttest makes Uptime Kuma databases for tests, with the tables that Kuma's own
// migrations make.
package kumaimporttest

import (
	"database/sql"
	_ "embed"
	"maps"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
	_ "modernc.org/sqlite" // the driver
)

//go:embed kuma-2.5.3.sql
var schema2 string

//go:embed kuma-3.0.0-beta.1.sql
var schema3 string

// Versions are the releases of Kuma there is a schema of
var Versions = []string{"2.5.3", "3.0.0-beta.1"}

// Row is the columns to set of a new row. The others get what Kuma's table gives them.
type Row map[string]any

// DB is a Kuma database in a file of the test's own
type DB struct {
	t    testing.TB
	db   *sql.DB
	Path string
}

// New makes the database of a new install of the version, which is one of Versions
func New(t testing.TB, version string) *DB {
	t.Helper()
	schema := map[string]string{"2.5.3": schema2, "3.0.0-beta.1": schema3}[version]
	require.NotEmpty(t, schema, "no schema of Uptime Kuma %s", version)
	path := filepath.Join(t.TempDir(), "kuma.db")
	// The file needs to survive the test and not a crash
	db, err := sql.Open("sqlite", path+"?_pragma=synchronous(OFF)&_pragma=journal_mode(MEMORY)")
	require.NoError(t, err)
	db.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = db.Close() })
	k := &DB{t: t, db: db, Path: path}
	k.Exec(schema)
	return k
}

// Exec runs SQL on the database
func (k *DB) Exec(query string, args ...any) {
	k.t.Helper()
	_, err := k.db.Exec(query, args...)
	require.NoError(k.t, err)
}

// Insert adds a row to a table and returns its id
func (k *DB) Insert(table string, values Row) int64 {
	k.t.Helper()
	columns := slices.Sorted(maps.Keys(values))
	args := make([]any, len(columns))
	for i, column := range columns {
		args[i] = values[column]
	}
	query := `INSERT INTO "` + table + `" ("` + strings.Join(columns, `", "`) + `") VALUES (?` + strings.Repeat(", ?", len(columns)-1) + `)`
	result, err := k.db.Exec(query, args...)
	require.NoError(k.t, err)
	id, err := result.LastInsertId()
	require.NoError(k.t, err)
	return id
}
