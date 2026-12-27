package status_page_test

import (
	"context"
	"fmt"
	"sync"
	"testing"
	"time"

	"peekaping/internal/dbtx"
	"peekaping/internal/modules/domain_status_page"
	"peekaping/internal/modules/monitor_status_page"
	"peekaping/internal/modules/status_page"
	"peekaping/internal/modules/workspace"
	"peekaping/internal/modules/workspace/workspacetest"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/uptrace/bun"
	"go.uber.org/zap"
)

// monitorsReadDuringASave starts save before the first read of a page's links, and gives it time to
// be written before the read goes on
type monitorsReadDuringASave struct {
	monitor_status_page.Service
	save  func() error
	saved chan error
}

func (m *monitorsReadDuringASave) GetMonitorsForStatusPage(ctx context.Context, id string) ([]*monitor_status_page.Model, error) {
	if m.saved == nil {
		m.saved = make(chan error, 1)
		written := make(chan struct{})
		go func() {
			m.saved <- m.save()
			close(written)
		}()
		select {
		case <-written:
		case <-time.After(300 * time.Millisecond):
		}
	}
	return m.Service.GetMonitorsForStatusPage(ctx, id)
}

// PP-40: a page that is saved while it is read is answered as one of the saves left it, never with
// the sections of one and the monitors of another
func TestStatusPageService_ReadsALayoutFromOneSave(t *testing.T) {
	withEachDatabase(t, func(t *testing.T, db *bun.DB, workspaceID, _ workspace.ID) {
		ctx := context.Background()
		logger := zap.NewNop().Sugar()
		links := monitor_status_page.NewService(monitor_status_page.NewSQLRepository(db), logger)
		serviceWith := func(monitors monitor_status_page.Service) status_page.Service {
			return status_page.NewService(status_page.NewSQLRepository(db), nil, monitors,
				domain_status_page.NewService(domain_status_page.NewSQLRepository(db), logger), logger,
				status_page.WithLimits(nil, dbtx.NewSQLTransactor(db)))
		}
		svc := serviceWith(links)
		first, second := uuid.NewString(), uuid.NewString()
		workspacetest.InsertMonitor(t, db, first)
		workspacetest.InsertMonitor(t, db, second)
		page, err := svc.Create(ctx, workspaceID, &status_page.CreateStatusPageDTO{Slug: "public", Title: "Public", MonitorIDs: []string{first, second}})
		require.NoError(t, err)

		// The section is empty, so that no link tells which save it is from
		during := &monitorsReadDuringASave{Service: links, save: func() error {
			_, err := svc.Update(ctx, workspaceID, page.ID, &status_page.UpdateStatusPageDTO{
				MonitorIDs: &[]string{second, first}, Sections: &[]status_page.StatusPageSectionDTO{{Name: "Web"}},
			})
			return err
		}}
		before, err := serviceWith(during).FindByIDWithMonitors(ctx, workspaceID, page.ID)
		require.NoError(t, err)
		assert.Empty(t, before.Sections)
		assert.Equal(t, []string{first, second}, before.MonitorIDs)

		require.NoError(t, <-during.saved)
		after, err := svc.FindByIDWithMonitors(ctx, workspaceID, page.ID)
		require.NoError(t, err)
		assert.Len(t, after.Sections, 1)
		assert.Equal(t, []string{second, first}, after.MonitorIDs)
	})
}

// PP-40: saves of one page's sections at the same time leave the sections of one of them
func TestStatusPageService_SavesOfSectionsComeOneAfterTheOther(t *testing.T) {
	withEachDatabase(t, func(t *testing.T, db *bun.DB, workspaceID, _ workspace.ID) {
		ctx := context.Background()
		logger := zap.NewNop().Sugar()
		svc := status_page.NewService(status_page.NewSQLRepository(db), nil,
			monitor_status_page.NewService(monitor_status_page.NewSQLRepository(db), logger),
			domain_status_page.NewService(domain_status_page.NewSQLRepository(db), logger), logger,
			status_page.WithLimits(nil, dbtx.NewSQLTransactor(db)))
		monitorID := uuid.NewString()
		workspacetest.InsertMonitor(t, db, monitorID)
		page, err := svc.Create(ctx, workspaceID, &status_page.CreateStatusPageDTO{Slug: "public", Title: "Public"})
		require.NoError(t, err)

		const saves = 8
		errs := make([]error, saves)
		var wg sync.WaitGroup
		for i := range saves {
			wg.Go(func() {
				_, errs[i] = svc.Update(ctx, workspaceID, page.ID, &status_page.UpdateStatusPageDTO{
					Sections: &[]status_page.StatusPageSectionDTO{{Name: fmt.Sprintf("Save %d", i), MonitorIDs: []string{monitorID}}},
				})
			})
		}
		wg.Wait()
		for _, err := range errs {
			require.NoError(t, err)
		}

		sections, links, err := svc.GetLayoutForStatusPage(ctx, page.ID)
		require.NoError(t, err)
		require.Len(t, sections, 1)
		require.Len(t, links, 1)
		assert.Equal(t, sections[0].ID, links[0].SectionID)
	})
}
