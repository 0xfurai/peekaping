package bruteforce_test

import (
	"context"
	"database/sql"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"peekaping/cmd/bun/migrations"
	"peekaping/internal/config"
	"peekaping/internal/infra"
	"peekaping/internal/modules/bruteforce"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/uptrace/bun"
	"github.com/uptrace/bun/dialect/pgdialect"
	"github.com/uptrace/bun/driver/pgdriver"
	"github.com/uptrace/bun/migrate"
	"go.uber.org/zap"
)

const (
	maxAttempts = 3
	window      = time.Minute
	lockout     = 5 * time.Minute

	key      = "192.0.2.1:admin@example.com"
	otherKey = "192.0.2.1:other@example.com"
)

// sqliteDB opens a SQLite database the way the app does, with one connection.
func sqliteDB(t *testing.T) *bun.DB {
	t.Helper()
	db, err := infra.ProvideSQLDB(&config.Config{DBType: "sqlite", DBName: filepath.Join(t.TempDir(), "lockout.db")}, zap.NewNop().Sugar())
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, db.Close()) })
	return db
}

// postgresDB opens an empty schema in the database at PEE_TEST_POSTGRES_DSN.
func postgresDB(t *testing.T) *bun.DB {
	t.Helper()
	dsn := os.Getenv("PEE_TEST_POSTGRES_DSN")
	if dsn == "" {
		t.Skip("set PEE_TEST_POSTGRES_DSN to run the PostgreSQL tests")
	}
	admin := bun.NewDB(sql.OpenDB(pgdriver.NewConnector(pgdriver.WithDSN(dsn))), pgdialect.New())
	schema := "lockout_" + strings.ReplaceAll(uuid.NewString(), "-", "")
	_, err := admin.Exec("CREATE SCHEMA ?", bun.Ident(schema))
	require.NoError(t, err)
	connector := pgdriver.NewConnector(pgdriver.WithDSN(dsn), pgdriver.WithConnParams(map[string]any{"search_path": schema}))
	db := bun.NewDB(sql.OpenDB(connector), pgdialect.New())
	t.Cleanup(func() {
		require.NoError(t, db.Close())
		_, err := admin.Exec("DROP SCHEMA ? CASCADE", bun.Ident(schema))
		require.NoError(t, err)
		require.NoError(t, admin.Close())
	})
	return db
}

// forEachBackend runs fn against a lockout service on every database backend.
func forEachBackend(t *testing.T, fn func(t *testing.T, svc bruteforce.Service)) {
	sqlBackend := func(open func(*testing.T) *bun.DB) func(*testing.T) {
		return func(t *testing.T) {
			db := open(t)
			ctx := context.Background()
			migrator := migrate.NewMigrator(db, migrations.Migrations)
			require.NoError(t, migrator.Init(ctx))
			_, err := migrator.Migrate(ctx)
			require.NoError(t, err)
			fn(t, bruteforce.NewService(bruteforce.NewSQLRepository(db), zap.NewNop().Sugar()))
		}
	}
	t.Run("SQLite", sqlBackend(sqliteDB))
	t.Run("Postgres", sqlBackend(postgresDB))
}

// fail records n failed logins for k at now and returns the last result.
func fail(t *testing.T, svc bruteforce.Service, k string, now time.Time, n int) (bool, time.Time) {
	t.Helper()
	var locked bool
	var until time.Time
	for range n {
		var err error
		locked, until, err = svc.OnFailure(context.Background(), k, now, window, maxAttempts, lockout)
		require.NoError(t, err)
	}
	return locked, until
}

func isLocked(t *testing.T, svc bruteforce.Service, k string) (bool, time.Time) {
	t.Helper()
	locked, until, err := svc.IsLocked(context.Background(), k)
	require.NoError(t, err)
	return locked, until
}

func TestLockout_LocksAKeyAfterMaxFailuresInTheWindow(t *testing.T) {
	forEachBackend(t, func(t *testing.T, svc bruteforce.Service) {
		now := time.Now()

		locked, _ := fail(t, svc, key, now, maxAttempts-1)
		assert.False(t, locked, "one failure short of the limit")
		locked, _ = isLocked(t, svc, key)
		assert.False(t, locked)

		locked, until := fail(t, svc, key, now, 1)
		assert.True(t, locked, "the failure that reaches the limit locks")
		assert.WithinDuration(t, now.Add(lockout), until, time.Millisecond)

		locked, until = isLocked(t, svc, key)
		assert.True(t, locked)
		assert.WithinDuration(t, now.Add(lockout), until, time.Millisecond)

		locked, _ = fail(t, svc, otherKey, now, maxAttempts-1)
		assert.False(t, locked, "another account from the same IP keeps its own count")
		locked, _ = isLocked(t, svc, otherKey)
		assert.False(t, locked)
	})
}

func TestLockout_ALimitOfOneLocksOnTheFirstFailure(t *testing.T) {
	forEachBackend(t, func(t *testing.T, svc bruteforce.Service) {
		now := time.Now()

		locked, until, err := svc.OnFailure(context.Background(), key, now, window, 1, lockout)
		require.NoError(t, err)
		assert.True(t, locked)
		assert.WithinDuration(t, now.Add(lockout), until, time.Millisecond)
		locked, _ = isLocked(t, svc, key)
		assert.True(t, locked)
	})
}

func TestLockout_ResetClearsFailuresAndLock(t *testing.T) {
	forEachBackend(t, func(t *testing.T, svc bruteforce.Service) {
		ctx := context.Background()
		now := time.Now()

		fail(t, svc, key, now, maxAttempts-1)
		require.NoError(t, svc.Reset(ctx, key))
		locked, _ := fail(t, svc, key, now, maxAttempts-1)
		assert.False(t, locked, "failures before a successful login don't count")

		locked, _ = fail(t, svc, key, now, 1)
		require.True(t, locked)
		require.NoError(t, svc.Reset(ctx, key))
		locked, _ = isLocked(t, svc, key)
		assert.False(t, locked, "a reset lifts the lock")
	})
}

func TestLockout_FailuresOutsideTheWindowStartOver(t *testing.T) {
	forEachBackend(t, func(t *testing.T, svc bruteforce.Service) {
		start := time.Now().Add(-2 * window)
		later := start.Add(window + time.Second)

		fail(t, svc, key, start, maxAttempts-1)
		locked, _ := fail(t, svc, key, later, maxAttempts-1)
		assert.False(t, locked, "the count restarted at the first failure past the window")

		locked, _ = fail(t, svc, key, later, 1)
		assert.True(t, locked)
	})
}

func TestLockout_LockEndsWhenItsTimePasses(t *testing.T) {
	forEachBackend(t, func(t *testing.T, svc bruteforce.Service) {
		past := time.Now().Add(-lockout - time.Second)

		locked, _ := fail(t, svc, key, past, maxAttempts)
		require.True(t, locked)

		locked, _ = isLocked(t, svc, key)
		assert.False(t, locked)
	})
}

// forEachRepository runs fn against the login state repository on every database backend.
func forEachRepository(t *testing.T, fn func(t *testing.T, repo bruteforce.Repository)) {
	sqlBackend := func(open func(*testing.T) *bun.DB) func(*testing.T) {
		return func(t *testing.T) {
			db := open(t)
			ctx := context.Background()
			migrator := migrate.NewMigrator(db, migrations.Migrations)
			require.NoError(t, migrator.Init(ctx))
			_, err := migrator.Migrate(ctx)
			require.NoError(t, err)
			fn(t, bruteforce.NewSQLRepository(db))
		}
	}
	t.Run("SQLite", sqlBackend(sqliteDB))
	t.Run("Postgres", sqlBackend(postgresDB))
}

// seed stores a row: its failure window started at firstFail, and its lock ends at lockedUntil
// (nil for none).
func seed(t *testing.T, repo bruteforce.Repository, k string, firstFail time.Time, lockedUntil *time.Time) {
	t.Helper()
	_, err := repo.Create(context.Background(), &bruteforce.Model{Key: k, FailCount: 1, FirstFailAt: firstFail, LockedUntil: lockedUntil})
	require.NoError(t, err)
}

func stored(t *testing.T, repo bruteforce.Repository, k string) bool {
	t.Helper()
	m, err := repo.FindByKey(context.Background(), k)
	require.NoError(t, err)
	return m != nil
}

func TestDeleteExpired_DeletesRowsWhoseWindowAndLockHaveEnded(t *testing.T) {
	forEachRepository(t, func(t *testing.T, repo bruteforce.Repository) {
		now := time.Now()
		over := now.Add(-window - time.Second)
		stillLocked := now.Add(time.Minute)
		lockEnded := now.Add(-time.Second)
		seed(t, repo, "198.51.100.1:window-over@example.com", over, nil)
		seed(t, repo, "198.51.100.2:still-locked@example.com", over, &stillLocked)
		seed(t, repo, "198.51.100.3:inside-window@example.com", now.Add(-window+time.Second), nil)
		seed(t, repo, "198.51.100.4:lock-ended@example.com", over, &lockEnded)

		deleted, err := repo.DeleteExpired(context.Background(), now, window, 10*window)
		require.NoError(t, err)

		assert.EqualValues(t, 2, deleted)
		assert.False(t, stored(t, repo, "198.51.100.1:window-over@example.com"), "window over, no lock")
		assert.True(t, stored(t, repo, "198.51.100.2:still-locked@example.com"), "window over, still locked")
		assert.True(t, stored(t, repo, "198.51.100.3:inside-window@example.com"), "inside its window")
		assert.False(t, stored(t, repo, "198.51.100.4:lock-ended@example.com"), "lock ended, window over")
	})
}

func TestDeleteExpired_AnAccountKeyGoesByTheAccountWindow(t *testing.T) {
	forEachRepository(t, func(t *testing.T, repo bruteforce.Repository) {
		now := time.Now()
		ipWindow, accountWindow := time.Minute, 10*time.Minute
		// older than the address window, younger than the account window
		seed(t, repo, "account:inside@example.com", now.Add(-5*time.Minute), nil)
		seed(t, repo, "198.51.100.1:inside@example.com", now.Add(-5*time.Minute), nil)
		seed(t, repo, "account:over@example.com", now.Add(-11*time.Minute), nil)

		deleted, err := repo.DeleteExpired(context.Background(), now, ipWindow, accountWindow)
		require.NoError(t, err)

		assert.EqualValues(t, 2, deleted)
		assert.True(t, stored(t, repo, "account:inside@example.com"), "the account window is longer")
		assert.False(t, stored(t, repo, "198.51.100.1:inside@example.com"))
		assert.False(t, stored(t, repo, "account:over@example.com"))
	})
}

func TestStateCleaner_GoesByTheWindowsTheGuardsAreConfiguredWith(t *testing.T) {
	forEachRepository(t, func(t *testing.T, repo bruteforce.Repository) {
		now := time.Now()
		cleaner := bruteforce.NewStateCleaner(repo, &config.Config{BruteforceWindow: 2 * time.Minute, BruteforceAccountWindow: 20 * time.Minute})
		seed(t, repo, "198.51.100.1:old@example.com", now.Add(-3*time.Minute), nil)
		seed(t, repo, "198.51.100.2:recent@example.com", now.Add(-time.Minute), nil)
		seed(t, repo, "account:old@example.com", now.Add(-21*time.Minute), nil)
		seed(t, repo, "account:recent@example.com", now.Add(-10*time.Minute), nil)

		deleted, err := cleaner.DeleteExpired(context.Background(), now)
		require.NoError(t, err)

		assert.EqualValues(t, 2, deleted)
		assert.False(t, stored(t, repo, "198.51.100.1:old@example.com"))
		assert.True(t, stored(t, repo, "198.51.100.2:recent@example.com"))
		assert.False(t, stored(t, repo, "account:old@example.com"))
		assert.True(t, stored(t, repo, "account:recent@example.com"))
	})
}

// An interface that holds a nil *StateCleaner is not nil, so the cleanup calls it
func TestStateCleaner_ANilCleanerDeletesNothing(t *testing.T) {
	var cleaner *bruteforce.StateCleaner

	deleted, err := cleaner.DeleteExpired(context.Background(), time.Now())

	require.NoError(t, err)
	assert.EqualValues(t, 0, deleted)
}

func TestDeleteExpired_ADeletedKeyCountsFromOneAgain(t *testing.T) {
	forEachRepository(t, func(t *testing.T, repo bruteforce.Repository) {
		ctx := context.Background()
		svc := bruteforce.NewService(repo, zap.NewNop().Sugar())
		past := time.Now().Add(-2 * window)
		fail(t, svc, key, past, maxAttempts-1)

		deleted, err := repo.DeleteExpired(ctx, time.Now(), window, window)
		require.NoError(t, err)
		require.EqualValues(t, 1, deleted)
		assert.False(t, stored(t, repo, key), "the row is gone")

		fail(t, svc, key, time.Now(), 1)
		m, err := repo.FindByKey(ctx, key)
		require.NoError(t, err)
		require.NotNil(t, m)
		assert.Equal(t, 1, m.FailCount, "a new failure for a deleted key is the first")
	})
}

func TestLockout_SimultaneousFirstFailuresForANewKeyAllCount(t *testing.T) {
	forEachBackend(t, func(t *testing.T, svc bruteforce.Service) {
		const n = 20
		now := time.Now()
		start := make(chan struct{})
		var wg sync.WaitGroup
		errs := make([]error, n)
		lockedResults := make([]bool, n)
		for i := range n {
			wg.Add(1)
			go func() {
				defer wg.Done()
				<-start
				// max is n, so the lock sets only when all n failures count
				lockedResults[i], _, errs[i] = svc.OnFailure(context.Background(), key, now, window, n, lockout)
			}()
		}
		close(start)
		wg.Wait()

		locks := 0
		for i := range n {
			require.NoError(t, errs[i], "failure %d", i)
			if lockedResults[i] {
				locks++
			}
		}
		assert.Equal(t, 1, locks, "only the n-th counted failure reaches the limit")
		locked, _ := isLocked(t, svc, key)
		assert.True(t, locked, "all %d simultaneous first failures counted", n)
	})
}

func TestLockout_AResetBetweenFailuresDoesNotFailOne(t *testing.T) {
	forEachBackend(t, func(t *testing.T, svc bruteforce.Service) {
		const workers, rounds = 8, 100
		ctx := context.Background()
		now := time.Now()
		start := make(chan struct{})
		var wg sync.WaitGroup
		errs := make(chan error, 2*workers*rounds)
		run := func(op func() error) {
			wg.Add(1)
			go func() {
				defer wg.Done()
				<-start
				for range rounds {
					if err := op(); err != nil {
						errs <- err
					}
				}
			}()
		}
		for range workers {
			run(func() error {
				_, _, err := svc.OnFailure(ctx, key, now, window, 1000000, lockout)
				return err
			})
			run(func() error { return svc.Reset(ctx, key) })
		}
		close(start)
		wg.Wait()
		close(errs)
		for err := range errs {
			assert.NoError(t, err, "a failed login must not fail because a reset deleted the row")
		}
	})
}
