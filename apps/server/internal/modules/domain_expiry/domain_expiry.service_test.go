package domain_expiry_test

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"peekaping/cmd/bun/migrations"
	"peekaping/internal/config"
	"peekaping/internal/infra"
	"peekaping/internal/modules/domain_expiry"
	"peekaping/internal/modules/events"
	"peekaping/internal/modules/events/eventstest"
	"peekaping/internal/modules/healthcheck/executor"
	"peekaping/internal/modules/monitor"
	"peekaping/internal/modules/shared"
	"peekaping/internal/modules/workspace"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/uptrace/bun"
	"github.com/uptrace/bun/dialect/pgdialect"
	"github.com/uptrace/bun/driver/pgdriver"
	"github.com/uptrace/bun/migrate"
	"go.uber.org/zap"
)

func sqliteDB(t *testing.T) *bun.DB {
	t.Helper()
	db, err := infra.ProvideSQLDB(&config.Config{DBType: "sqlite", DBName: filepath.Join(t.TempDir(), "domain_expiry.db")}, zap.NewNop().Sugar())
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
	schema := "domain_expiry_" + strings.ReplaceAll(uuid.NewString(), "-", "")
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

// fakeLookup answers with the dates and errors it is given, by domain
type fakeLookup struct {
	dates map[string]time.Time
	errs  map[string]error
	asked []string
}

func (l *fakeLookup) ExpiresAt(_ context.Context, domain string) (time.Time, error) {
	l.asked = append(l.asked, domain)
	if err := l.errs[domain]; err != nil {
		return time.Time{}, err
	}
	return l.dates[domain], nil
}

type fixture struct {
	t        *testing.T
	service  *domain_expiry.ServiceImpl
	repo     domain_expiry.Repository
	monitors monitor.MonitorRepository
	lookup   *fakeLookup
	bus      *eventstest.Bus
	now      time.Time
	// workspaceID is a workspace of the test's own
	workspaceID workspace.ID

	mu        sync.Mutex
	published []domain_expiry.Event
}

// forEachBackend runs fn against the service on every database backend, at noon on 1 March 2027
func forEachBackend(t *testing.T, fn func(t *testing.T, f *fixture)) {
	for name, open := range map[string]func(*testing.T) *bun.DB{"sqlite": sqliteDB, "postgres": postgresDB} {
		t.Run(name, func(t *testing.T) {
			db := open(t)
			ctx := context.Background()
			migrator := migrate.NewMigrator(db, migrations.Migrations)
			require.NoError(t, migrator.Init(ctx))
			_, err := migrator.Migrate(ctx)
			require.NoError(t, err)

			workspaceID := workspace.ID(uuid.NewString())
			_, err = db.NewRaw("INSERT INTO workspaces (id, name) VALUES (?, ?)", string(workspaceID), "Test").Exec(ctx)
			require.NoError(t, err)

			f := &fixture{
				t: t, repo: domain_expiry.NewSQLRepository(db), monitors: monitor.NewSQLRepository(db),
				workspaceID: workspaceID, lookup: &fakeLookup{dates: map[string]time.Time{}, errs: map[string]error{}}, bus: eventstest.NewBus(),
				now: time.Date(2027, 3, 1, 12, 0, 0, 0, time.UTC),
			}
			logger := zap.NewNop().Sugar()
			f.service = domain_expiry.NewService(f.repo, f.monitors, executor.NewExecutorRegistry(logger), f.lookup, f.bus, logger)
			f.service.SetClock(func() time.Time { return f.now })
			events.Subscribe(events.NewSubscriber(f.bus, "test"), domain_expiry.DomainExpiry, func(_ context.Context, e domain_expiry.Event) {
				f.mu.Lock()
				defer f.mu.Unlock()
				f.published = append(f.published, e)
			})
			fn(t, f)
		})
	}
}

// monitor stores an active monitor of host that has the setting on
func (f *fixture) monitor(host string, edit ...func(*monitor.Model)) string {
	f.t.Helper()
	m := &monitor.Model{
		WorkspaceID: f.workspaceID, Type: "tcp", Name: "Monitor of " + host, Interval: 60, Timeout: 16, RetryInterval: 60,
		Active: true, Config: fmt.Sprintf(`{"host":%q,"port":443}`, host), DomainExpiryNotification: true,
	}
	for _, change := range edit {
		change(m)
	}
	made, err := f.monitors.Create(context.Background(), f.workspaceID, m)
	require.NoError(f.t, err)
	return made.ID
}

func (f *fixture) update(id string, model *monitor.UpdateModel) {
	f.t.Helper()
	model.ID = &id
	require.NoError(f.t, f.monitors.UpdatePartialAnyWorkspace(context.Background(), id, model))
}

// expiresIn sets when the domain expires, as its registry says it
func (f *fixture) expiresIn(domain string, days float64) {
	f.lookup.dates[domain] = f.now.Add(time.Duration(days * 24 * float64(time.Hour)))
}

// check makes a pass and returns the events it published
func (f *fixture) check() []domain_expiry.Event {
	f.t.Helper()
	require.NoError(f.t, f.service.Check(context.Background()))
	return f.events()
}

func (f *fixture) events() []domain_expiry.Event {
	f.mu.Lock()
	defer f.mu.Unlock()
	published := f.published
	f.published = nil
	return published
}

func (f *fixture) state(id string) *domain_expiry.State {
	f.t.Helper()
	state, err := f.repo.FindByMonitorID(context.Background(), id)
	require.NoError(f.t, err)
	require.NotNil(f.t, state)
	return state
}

func TestCheck_NotifiesAt30And14And7And1DaysAndOnceExpired(t *testing.T) {
	forEachBackend(t, func(t *testing.T, f *fixture) {
		id := f.monitor("shop.example.co.uk")
		start := f.now
		f.expiresIn("example.co.uk", 35)
		expiry := f.lookup.dates["example.co.uk"]

		notified := map[int]int{}
		for day := 0; day <= 60; day++ {
			f.now = start.Add(time.Duration(day) * 24 * time.Hour)
			for _, event := range f.check() {
				assert.Equal(t, "example.co.uk", event.Domain)
				assert.True(t, expiry.Equal(event.ExpiresAt))
				assert.Equal(t, []string{id}, event.MonitorIDs)
				notified[event.DaysRemaining]++
			}
			assert.Empty(t, f.check(), "a second pass on the same day has nothing to add")
		}

		assert.Equal(t, map[int]int{30: 1, 14: 1, 7: 1, 1: 1, 0: 1}, notified)
	})
}

func TestCheck_FirstSeenInsideSeveralDaysNotifiesForTheNearestOnly(t *testing.T) {
	forEachBackend(t, func(t *testing.T, f *fixture) {
		f.monitor("example.com")
		f.expiresIn("example.com", 5.5)

		published := f.check()

		require.Len(t, published, 1)
		assert.Equal(t, 6, published[0].DaysRemaining)
		f.now = f.now.Add(3 * 24 * time.Hour)
		assert.Empty(t, f.check(), "2.5 days left, and 1 day is next")
		f.now = f.now.Add(2 * 24 * time.Hour)
		published = f.check()
		require.Len(t, published, 1)
		assert.Equal(t, 1, published[0].DaysRemaining)
	})
}

func TestCheck_LooksADomainUpOnceADayForAllItsMonitors(t *testing.T) {
	forEachBackend(t, func(t *testing.T, f *fixture) {
		f.monitor("www.example.com")
		f.monitor("api.example.com")
		f.expiresIn("example.com", 200)

		assert.Empty(t, f.check())
		assert.Equal(t, []string{"example.com"}, f.lookup.asked)

		f.now = f.now.Add(23 * time.Hour)
		f.check()
		assert.Len(t, f.lookup.asked, 1, "not due yet")

		f.now = f.now.Add(time.Hour)
		f.check()
		assert.Len(t, f.lookup.asked, 2, "due a day later")
	})
}

func TestCheck_LeavesOutMonitorsThatAreOffPausedOrDeleted(t *testing.T) {
	forEachBackend(t, func(t *testing.T, f *fixture) {
		f.monitor("off.com", func(m *monitor.Model) { m.DomainExpiryNotification = false })
		f.monitor("paused.com", func(m *monitor.Model) { m.Active = false })
		deleted := f.monitor("deleted.com")
		require.NoError(t, f.monitors.Delete(context.Background(), f.workspaceID, deleted))

		assert.Empty(t, f.check())
		assert.Empty(t, f.lookup.asked)
	})
}

func TestCheck_SaysWhichMonitorsWereNotifiedAlready(t *testing.T) {
	forEachBackend(t, func(t *testing.T, f *fixture) {
		first := f.monitor("www.example.com")
		f.expiresIn("example.com", 10)
		require.Len(t, f.check(), 1)

		second := f.monitor("api.example.com")
		published := f.check()

		require.Len(t, published, 1)
		assert.Equal(t, []string{second}, published[0].MonitorIDs)
		assert.Equal(t, []string{first}, published[0].NotifiedMonitorIDs)

		f.now = f.now.Add(4 * 24 * time.Hour)
		published = f.check()
		require.Len(t, published, 1, "one event for both at the next day")
		assert.ElementsMatch(t, []string{first, second}, published[0].MonitorIDs)
		assert.Empty(t, published[0].NotifiedMonitorIDs)
	})
}

func TestCheck_StartsOverWhenTheDomainIsRenewedOrTheTargetChanges(t *testing.T) {
	forEachBackend(t, func(t *testing.T, f *fixture) {
		id := f.monitor("example.com")
		f.expiresIn("example.com", 10)
		require.Len(t, f.check(), 1)

		f.now = f.now.Add(24 * time.Hour)
		f.expiresIn("example.com", 25)
		published := f.check()
		require.Len(t, published, 1, "renewed, for less than 30 days")
		assert.Equal(t, 25, published[0].DaysRemaining)

		f.expiresIn("example.org", 3)
		moved := `{"host":"example.org","port":443}`
		f.update(id, &monitor.UpdateModel{Config: &moved})
		published = f.check()
		require.Len(t, published, 1, "looked up at once, with no wait for the next day")
		assert.Equal(t, "example.org", published[0].Domain)
		assert.Equal(t, "example.org", f.state(id).Domain)
	})
}

func TestCheck_AFailedLookupKeepsTheLastDateAndIsTriedAgainWithinTheHour(t *testing.T) {
	forEachBackend(t, func(t *testing.T, f *fixture) {
		id := f.monitor("example.com")
		f.expiresIn("example.com", 8)
		expiry := f.lookup.dates["example.com"]
		f.check()
		checked := f.now

		f.now = f.now.Add(24 * time.Hour)
		f.lookup.errs["example.com"] = errors.New("connection refused")
		published := f.check()

		require.Len(t, published, 1, "the last date read still notifies")
		assert.Equal(t, 7, published[0].DaysRemaining)
		state := f.state(id)
		assert.Equal(t, domain_expiry.ReasonFailed, state.Reason)
		assert.True(t, expiry.Equal(*state.ExpiresAt))
		assert.True(t, checked.Equal(*state.CheckedAt))
		found, err := f.monitors.FindByIDAnyWorkspace(context.Background(), id)
		require.NoError(t, err)
		assert.Equal(t, shared.MonitorStatusDown, found.Status, "the status the monitor was made with")

		f.now = f.now.Add(time.Hour)
		delete(f.lookup.errs, "example.com")
		f.check()
		assert.Equal(t, domain_expiry.ReasonNone, f.state(id).Reason)
	})
}

// Registries renew a domain at the last moment: nobody is told it expired by a date read before
func TestCheck_ADomainPastItsDateIsNotExpiredUntilALookupSaysSo(t *testing.T) {
	forEachBackend(t, func(t *testing.T, f *fixture) {
		f.monitor("example.com")
		f.expiresIn("example.com", 0.5)
		require.Len(t, f.check(), 1)

		f.now = f.now.Add(13 * time.Hour)
		f.lookup.errs["example.com"] = errors.New("timeout")
		assert.Empty(t, f.check(), "past the date, which wasn't read again")

		f.now = f.now.Add(time.Hour)
		delete(f.lookup.errs, "example.com")
		published := f.check()
		require.Len(t, published, 1)
		assert.Zero(t, published[0].DaysRemaining)
	})
}

func TestCheck_SaysWhyThereIsNoDate(t *testing.T) {
	forEachBackend(t, func(t *testing.T, f *fixture) {
		id := f.monitor("192.168.1.10")

		assert.Empty(t, f.check())

		state := f.state(id)
		assert.Equal(t, domain_expiry.ReasonNoDomain, state.Reason)
		assert.Empty(t, state.Domain)
		assert.Nil(t, state.ExpiresAt)
		assert.Empty(t, f.lookup.asked)

		for domain, want := range map[string]domain_expiry.Reason{
			"unsupported.com": domain_expiry.ReasonUnsupported,
			"missing.com":     domain_expiry.ReasonNotFound,
			"nodate.com":      domain_expiry.ReasonNoDate,
		} {
			f.lookup.errs[domain] = domain_expiry.ErrorOf(want)
			id := f.monitor(domain)
			f.check()
			assert.Equal(t, want, f.state(id).Reason, domain)
			assert.True(t, f.now.Add(24*time.Hour).Equal(f.state(id).NextLookupAt), domain)
		}
	})
}

func TestCheck_AFailedPublishIsTriedAgain(t *testing.T) {
	forEachBackend(t, func(t *testing.T, f *fixture) {
		f.monitor("example.com")
		f.expiresIn("example.com", 10)
		f.service.SetEventBus(refusingBus{})
		require.Error(t, f.service.Check(context.Background()))

		f.service.SetEventBus(f.bus)
		assert.Len(t, f.check(), 1)
		assert.Empty(t, f.check())
	})
}

type refusingBus struct{ events.EventBus }

func (refusingBus) PublishMessage(context.Context, events.Message) error {
	return errors.New("redis is down")
}

func TestCheck_LooksUpAtMostTwentyDomainsAPass(t *testing.T) {
	forEachBackend(t, func(t *testing.T, f *fixture) {
		for i := range 25 {
			domain := fmt.Sprintf("example-%d.com", i)
			f.monitor(domain)
			f.expiresIn(domain, 100)
		}

		f.check()
		assert.Len(t, f.lookup.asked, 20)
		f.check()
		assert.Len(t, f.lookup.asked, 25)
	})
}

// Domains whose lookups keep failing are due again every hour. They must not keep the others waiting.
func TestCheck_LooksUpTheDomainThatWaitsLongestFirst(t *testing.T) {
	forEachBackend(t, func(t *testing.T, f *fixture) {
		for i := range 45 {
			domain := fmt.Sprintf("example-%d.com", i)
			f.monitor(domain)
			f.lookup.errs[domain] = errors.New("timeout")
		}

		for range 3 {
			f.check()
			f.now = f.now.Add(2 * time.Hour)
		}

		asked := map[string]bool{}
		for _, domain := range f.lookup.asked {
			asked[domain] = true
		}
		assert.Len(t, asked, 45, "three passes of twenty reach every domain")
	})
}

func TestGet_AnswersTheDaysThatRemain(t *testing.T) {
	forEachBackend(t, func(t *testing.T, f *fixture) {
		id := f.monitor("example.com")
		ctx := context.Background()
		m, err := f.monitors.FindByID(ctx, f.workspaceID, id)
		require.NoError(t, err)
		info, err := f.service.Get(ctx, m)
		require.NoError(t, err)
		assert.Nil(t, info, "not looked at yet")

		f.expiresIn("example.com", 41.2)
		f.check()
		info, err = f.service.Get(ctx, m)
		require.NoError(t, err)
		require.NotNil(t, info.DaysRemaining)
		assert.Equal(t, 42, *info.DaysRemaining)
		assert.Equal(t, "example.com", info.Domain)

		f.now = f.now.Add(50 * 24 * time.Hour)
		info, err = f.service.Get(ctx, m)
		require.NoError(t, err)
		assert.Zero(t, *info.DaysRemaining)

		m.Config = `{"host":"www.example.com","port":443}`
		info, err = f.service.Get(ctx, m)
		require.NoError(t, err)
		assert.NotNil(t, info, "still the same domain")
		m.Config = `{"host":"example.org","port":443}`
		info, err = f.service.Get(ctx, m)
		require.NoError(t, err)
		assert.Nil(t, info, "the date is another domain's")
	})
}

func TestSave_ForADeletedMonitorDoesNothing(t *testing.T) {
	forEachBackend(t, func(t *testing.T, f *fixture) {
		require.NoError(t, f.repo.Save(context.Background(), &domain_expiry.State{MonitorID: uuid.NewString(), Domain: "example.com", NextLookupAt: f.now}))
	})
}
