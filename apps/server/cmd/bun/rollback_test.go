package main

import (
	"context"
	"os"
	"path/filepath"
	"regexp"
	"testing"

	"peekaping/cmd/bun/migrations"
	"peekaping/internal/config"

	"github.com/stretchr/testify/require"
	"github.com/uptrace/bun"
	"github.com/uptrace/bun/migrate"
)

// appTables lists the tables of the application: every table but bun's own bookkeeping ones.
func appTables(t *testing.T, db *bun.DB, cfg *config.DBConfig) []string {
	t.Helper()
	query := "SELECT name FROM sqlite_master WHERE type = 'table' AND name NOT LIKE 'sqlite_%'"
	if cfg.DBType == "postgres" {
		query = "SELECT table_name FROM information_schema.tables WHERE table_schema = current_schema()"
	}
	var names []string
	require.NoError(t, db.NewRaw(query).Scan(context.Background(), &names))
	var tables []string
	for _, name := range names {
		if name != "bun_migrations" && name != "bun_migration_locks" {
			tables = append(tables, name)
		}
	}
	return tables
}

func appliedMigrations(t *testing.T, db *bun.DB) int {
	t.Helper()
	ms, err := migrate.NewMigrator(db, migrations.Migrations).MigrationsWithStatus(context.Background())
	require.NoError(t, err)
	return len(ms.Applied())
}

// Every migration group rolls back, from the latest to an empty database, and the migrations
// apply again afterwards: `bun db rollback` works on any release's database.
func TestMigrationsRollBackToAnEmptyDatabaseAndMigrateUpAgain(t *testing.T) {
	eachBackend(t, func(t *testing.T, cfg *config.DBConfig) {
		db := initialized(t, cfg)
		ctx := context.Background()
		require.NoError(t, migrateUp(ctx, db, testLockWait))
		require.Equal(t, allMigrations(), appliedMigrations(t, db))
		require.NotEmpty(t, appTables(t, db, cfg))

		// A group is at least one migration, so as many rollbacks as migrations is a ceiling.
		for round := 0; appliedMigrations(t, db) > 0; round++ {
			require.Less(t, round, allMigrations(), "rollbacks stopped making progress")
			before := appliedMigrations(t, db)
			require.NoError(t, migrateDown(ctx, db, testLockWait), "roll back with %d migrations applied", before)
			require.Less(t, appliedMigrations(t, db), before)
		}
		require.Empty(t, appTables(t, db, cfg), "tables left after rolling back every group")

		require.NoError(t, migrateUp(ctx, db, testLockWait))
		require.Equal(t, allMigrations(), appliedMigrations(t, db))
	})
}

// bun runs a .tx. migration in a transaction of its own. A BEGIN fails on SQLite, and on
// PostgreSQL a COMMIT ends bun's transaction early, so the rest of the file runs outside it.
// PostgreSQL only warns about the BEGIN, so the roll back test above can't see it.
func TestTransactionalMigrationsDoNotManageTheirOwnTransaction(t *testing.T) {
	files, err := filepath.Glob("migrations/*.tx.*.sql")
	require.NoError(t, err)
	require.NotEmpty(t, files)
	statement := regexp.MustCompile(`(?im)^\s*(BEGIN|COMMIT|ROLLBACK|START\s+TRANSACTION)\b`)
	for _, file := range files {
		content, err := os.ReadFile(file)
		require.NoError(t, err)
		require.False(t, statement.Match(content), "%s controls its own transaction", file)
	}
}
