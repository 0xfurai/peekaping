package setting_test

import (
	"context"
	"database/sql"
	"os"
	"path/filepath"
	"peekaping/cmd/bun/migrations"
	"peekaping/internal/modules/setting"
	"peekaping/internal/modules/shared"
	"strings"
	"sync"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/uptrace/bun"
	"github.com/uptrace/bun/dialect/pgdialect"
	"github.com/uptrace/bun/dialect/sqlitedialect"
	"github.com/uptrace/bun/driver/pgdriver"
	"github.com/uptrace/bun/driver/sqliteshim"
	"github.com/uptrace/bun/migrate"
	"go.uber.org/zap"
)

const (
	racingReplicas = 8
	racingRounds   = 5
)

var initializedKeys = []string{
	"ACCESS_TOKEN_EXPIRED_IN",
	"REFRESH_TOKEN_EXPIRED_IN",
	shared.AccessTokenSecretKey,
	shared.RefreshTokenSecretKey,
}

// openReplica opens one api process's connection to the database under test.
type openReplica func(t *testing.T) *bun.DB

func migrateSchema(t *testing.T, db *bun.DB) {
	t.Helper()
	migrator := migrate.NewMigrator(db, migrations.Migrations)
	require.NoError(t, migrator.Init(context.Background()))
	_, err := migrator.Migrate(context.Background())
	require.NoError(t, err)
}

func TestInitializeSettings_ReplicasStartingTogether(t *testing.T) {
	t.Run("SQLite", func(t *testing.T) {
		sqlDB, err := sql.Open(sqliteshim.ShimName, filepath.Join(t.TempDir(), "replicas.db"))
		require.NoError(t, err)
		sqlDB.SetMaxOpenConns(1) // as infra.NewSQL does
		db := bun.NewDB(sqlDB, sqlitedialect.New())
		t.Cleanup(func() { require.NoError(t, db.Close()) })
		migrateSchema(t, db)
		// SQLite is a file one process opens, so the replicas share its connection.
		runReplicasStartingTogether(t, db, func(*testing.T) *bun.DB { return db })
	})
	t.Run("Postgres", func(t *testing.T) {
		dsn := os.Getenv("PEE_TEST_POSTGRES_DSN")
		if dsn == "" {
			t.Skip("set PEE_TEST_POSTGRES_DSN to run PostgreSQL integration checks")
		}
		admin := bun.NewDB(sql.OpenDB(pgdriver.NewConnector(pgdriver.WithDSN(dsn))), pgdialect.New())
		schema := "pp127_" + strings.ReplaceAll(uuid.NewString(), "-", "")
		_, err := admin.Exec("CREATE SCHEMA ?", bun.Ident(schema))
		require.NoError(t, err)
		t.Cleanup(func() {
			_, err := admin.Exec("DROP SCHEMA ? CASCADE", bun.Ident(schema))
			require.NoError(t, err)
			require.NoError(t, admin.Close())
		})
		// Each replica has a connection pool of its own, as each api process does.
		open := func(t *testing.T) *bun.DB {
			connector := pgdriver.NewConnector(pgdriver.WithDSN(dsn), pgdriver.WithConnParams(map[string]interface{}{"search_path": schema}))
			db := bun.NewDB(sql.OpenDB(connector), pgdialect.New())
			t.Cleanup(func() { _ = db.Close() })
			return db
		}
		db := open(t)
		migrateSchema(t, db)
		runReplicasStartingTogether(t, db, open)
	})
}

func runReplicasStartingTogether(t *testing.T, admin *bun.DB, open openReplica) {
	t.Helper()
	ctx := context.Background()
	replicas := make([]setting.Service, racingReplicas)
	for n := range replicas {
		replicas[n] = setting.NewService(setting.NewSQLRepository(open(t)), zap.NewNop().Sugar())
	}
	clear := func() {
		_, err := admin.NewDelete().TableExpr("settings").Where("1 = 1").Exec(ctx)
		require.NoError(t, err)
	}

	t.Run("fresh database", func(t *testing.T) {
		for range racingRounds {
			clear()
			seen := initializeTogether(t, replicas)
			for _, key := range initializedKeys {
				assertOneRowAllReplicasAgree(t, admin, key, seen)
			}
		}
	})

	t.Run("existing install keeps its settings", func(t *testing.T) {
		clear()
		installed := map[string]string{
			"ACCESS_TOKEN_EXPIRED_IN":    "5m",
			"REFRESH_TOKEN_EXPIRED_IN":   "24h",
			shared.AccessTokenSecretKey:  "access-secret-of-the-install",
			shared.RefreshTokenSecretKey: "refresh-secret-of-the-install",
		}
		for key, value := range installed {
			_, err := replicas[0].SetByKey(ctx, key, &setting.Model{Value: value, Type: "string"})
			require.NoError(t, err)
		}
		seen := initializeTogether(t, replicas)
		for key, value := range installed {
			assertOneRowAllReplicasAgree(t, admin, key, seen)
			assert.Equal(t, value, seen[0][key], key)
		}
	})
}

// initializeTogether runs InitializeSettings on every replica at once, and returns what each
// replica read under every key right after its own call returned.
func initializeTogether(t *testing.T, replicas []setting.Service) []map[string]string {
	t.Helper()
	ctx := context.Background()
	seen := make([]map[string]string, len(replicas))
	start := make(chan struct{})
	var wg sync.WaitGroup
	for n, replica := range replicas {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			if !assert.NoError(t, replica.InitializeSettings(ctx), "replica %d", n) {
				return
			}
			seen[n] = map[string]string{}
			for _, key := range initializedKeys {
				stored, err := replica.GetByKey(ctx, key)
				if assert.NoError(t, err) && assert.NotNil(t, stored, "replica %d, %s", n, key) {
					seen[n][key] = stored.Value
				}
			}
		}()
	}
	close(start)
	wg.Wait()
	return seen
}

func assertOneRowAllReplicasAgree(t *testing.T, db *bun.DB, key string, seen []map[string]string) {
	t.Helper()
	ctx := context.Background()
	var rows int
	var stored string
	require.NoError(t, db.NewSelect().TableExpr("settings").ColumnExpr("count(*)").Where("key = ?", key).Scan(ctx, &rows))
	assert.Equal(t, 1, rows, key)
	require.NoError(t, db.NewSelect().TableExpr("settings").Column("value").Where("key = ?", key).Scan(ctx, &stored))
	assert.NotEmpty(t, stored, key)
	for n, values := range seen {
		assert.Equal(t, stored, values[key], "replica %d read another %s than the stored one", n, key)
	}
}
