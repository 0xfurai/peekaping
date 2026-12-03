package infra

import (
	"database/sql"
	"net/url"
	"os"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/uptrace/bun/driver/pgdriver"
	"go.uber.org/zap"

	"peekaping/internal/config"
)

// A password such as "p@ss:w/rd#1?" is data, not connection string syntax. It runs on the
// PostgreSQL at PEE_TEST_POSTGRES_DSN, as a role made for the test.
func TestProvideSQLDB_ConnectsToPostgresWithAwkwardCredentials(t *testing.T) {
	adminDSN := os.Getenv("PEE_TEST_POSTGRES_DSN")
	if adminDSN == "" {
		t.Skip("set PEE_TEST_POSTGRES_DSN to run the PostgreSQL tests")
	}
	admin, err := url.Parse(adminDSN)
	require.NoError(t, err)
	adminDB := sql.OpenDB(pgdriver.NewConnector(pgdriver.WithDSN(adminDSN)))
	t.Cleanup(func() { _ = adminDB.Close() })

	const role, password = "pp193 u@s:e/r#1", "p@ss:w/rd#1?"
	// a run that was killed leaves its role behind
	_, err = adminDB.Exec(`DROP ROLE IF EXISTS "` + role + `"`)
	require.NoError(t, err)
	_, err = adminDB.Exec(`CREATE ROLE "` + role + `" LOGIN PASSWORD '` + password + `'`)
	require.NoError(t, err)
	t.Cleanup(func() { _, _ = adminDB.Exec(`DROP ROLE "` + role + `"`) })

	cfg := &config.Config{
		DBType: "postgres", DBHost: admin.Hostname(), DBPort: admin.Port(),
		DBName: "postgres", DBUser: role, DBPass: password,
	}

	db, err := ProvideSQLDB(cfg, zap.NewNop().Sugar())

	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	var current string
	require.NoError(t, db.QueryRow("SELECT current_user").Scan(&current))
	require.Equal(t, role, current)
}
