//go:build integration

package notification_channel_test

import (
	"context"
	"errors"
	"testing"

	"peekaping/internal/config"
	"peekaping/internal/dbtx"
	"peekaping/internal/infra"
	"peekaping/internal/modules/notification_channel"
	"peekaping/internal/modules/workspace"
	"peekaping/internal/testservice"

	"github.com/go-sql-driver/mysql"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
)

// MySQL has no UPDATE ... RETURNING. Check both the reply and the row on disk.
func TestSQLRepositoryReturnsSavedChannelMySQL(t *testing.T) {
	srv := testservice.MySQL(t)
	cfg := mysql.NewConfig()
	cfg.Net, cfg.Addr, cfg.User, cfg.Passwd = "tcp", srv.Addr, srv.User, srv.Password
	cfg.DBName, cfg.ParseTime = srv.Database, true
	db, err := infra.ProvideSQLDB(&config.Config{DBType: "mysql", DBUri: cfg.FormatDSN()}, zap.NewNop().Sugar())
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, db.Close()) })

	// Keep this table local to the test's connection, even on a shared MySQL server.
	db.SetMaxOpenConns(1)
	_, err = db.Exec(`CREATE TEMPORARY TABLE notification_channels (
		id VARCHAR(36) PRIMARY KEY, workspace_id VARCHAR(36) NOT NULL,
		name TEXT, type TEXT, active BOOLEAN, is_default BOOLEAN, events TEXT,
		config TEXT, created_at DATETIME, updated_at DATETIME
	) ENGINE=InnoDB`)
	require.NoError(t, err)
	ctx := context.Background()
	repo := notification_channel.NewSQLRepository(db)
	ws := workspace.ID("team")
	create := func(t *testing.T, event string) string {
		t.Helper()
		channel, err := repo.Create(ctx, ws, &notification_channel.Model{
			Name: "Ops", Type: "webhook", Active: true, Events: []string{event},
		})
		require.NoError(t, err)
		return channel.ID
	}

	check := func(t *testing.T, id string, updated *notification_channel.Model, err error) {
		t.Helper()
		require.NoError(t, err)
		require.NotNil(t, updated)
		stored, err := repo.FindByID(ctx, ws, id)
		require.NoError(t, err)
		require.Equal(t, stored, updated)
		require.Equal(t, []string{"up"}, updated.Events)
	}
	t.Run("PATCH", func(t *testing.T) {
		id := create(t, "down")
		updated, err := repo.UpdatePartial(ctx, ws, id, &notification_channel.UpdateModel{Events: []string{"up"}})
		check(t, id, updated, err)
	})
	t.Run("PUT keeps the selection", func(t *testing.T) {
		id := create(t, "up")
		change := &notification_channel.Model{Name: "Renamed", Type: "webhook", Active: true}
		updated, err := repo.UpdateFull(ctx, ws, id, change)
		check(t, id, updated, err)
		require.Equal(t, change.Name, updated.Name)
		updated, err = repo.UpdateFull(ctx, ws, id, change)
		check(t, id, updated, err)
	})
	t.Run("other workspace", func(t *testing.T) {
		id := create(t, "up")
		_, err := repo.UpdatePartial(ctx, "other", id, &notification_channel.UpdateModel{Events: []string{}})
		require.ErrorIs(t, err, notification_channel.ErrNotFound)
		saved, err := repo.FindByID(ctx, ws, id)
		require.NoError(t, err)
		require.Equal(t, []string{"up"}, saved.Events)
	})
	t.Run("joins the caller's transaction", func(t *testing.T) {
		id := create(t, "down")
		abort := errors.New("roll back")
		err := dbtx.NewSQLTransactor(db).WithTx(ctx, func(ctx context.Context) error {
			updated, err := repo.UpdatePartial(ctx, ws, id, &notification_channel.UpdateModel{Events: []string{"up"}})
			require.NoError(t, err)
			require.Equal(t, []string{"up"}, updated.Events)
			return abort
		})
		require.ErrorIs(t, err, abort)
		stored, err := repo.FindByID(ctx, ws, id)
		require.NoError(t, err)
		require.Equal(t, []string{"down"}, stored.Events)
	})
	t.Run("unreadable row rolls back", func(t *testing.T) {
		id := create(t, "up")
		_, err := db.Exec("UPDATE notification_channels SET events = '[', name = 'before' WHERE id = ?", id)
		require.NoError(t, err)
		after := "after"
		_, err = repo.UpdatePartial(ctx, ws, id, &notification_channel.UpdateModel{Name: &after})
		require.Error(t, err)
		var name string
		require.NoError(t, db.QueryRow("SELECT name FROM notification_channels WHERE id = ?", id).Scan(&name))
		require.Equal(t, "before", name)
	})
}
