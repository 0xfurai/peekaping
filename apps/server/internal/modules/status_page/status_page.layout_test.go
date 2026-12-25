package status_page_test

import (
	"context"
	"fmt"
	"sync"
	"testing"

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

// monitorsReadDuringSaves calls save before each read of a page's links, and undo after it, as
// requests that come in between do
type monitorsReadDuringSaves struct {
	monitor_status_page.Service
	save func(read int)
	undo func(read int)
	read int
}

func (m *monitorsReadDuringSaves) GetMonitorsForStatusPage(ctx context.Context, id string) ([]*monitor_status_page.Model, error) {
	m.read++
	m.save(m.read)
	links, err := m.Service.GetMonitorsForStatusPage(ctx, id)
	if m.undo != nil {
		m.undo(m.read)
	}
	return links, err
}

// PP-40: a page that is saved while it is read is answered as one of the saves left it, never with
// the sections of one and the monitors of another
func TestStatusPageService_ReadsALayoutFromOneSave(t *testing.T) {
	h := newHarness(t)
	ctx := context.Background()
	monitorID := h.monitor(t)
	web := []status_page.StatusPageSectionDTO{{Name: "Web", MonitorIDs: []string{monitorID}}}
	page := h.create(t, status_page.CreateStatusPageDTO{Slug: "public", Sections: web})
	saveUntil := func(last int) *monitorsReadDuringSaves {
		return &monitorsReadDuringSaves{Service: h.monitors, save: func(read int) {
			if read <= last {
				_, err := h.svc.Update(ctx, h.ws, page.ID, &status_page.UpdateStatusPageDTO{Sections: &web})
				require.NoError(t, err)
			}
		}}
	}
	reader := func(monitors monitor_status_page.Service) status_page.Service {
		return status_page.NewService(status_page.NewSQLRepository(h.db), nil, monitors, h.domains, zap.NewNop().Sugar())
	}

	read, err := reader(saveUntil(1)).FindByIDWithMonitors(ctx, h.ws, page.ID)
	require.NoError(t, err)
	require.Len(t, read.Sections, 1)
	assert.Equal(t, []string{monitorID}, read.Sections[0].MonitorIDs)

	_, err = reader(saveUntil(100)).FindByIDWithMonitors(ctx, h.ws, page.ID)
	assert.ErrorContains(t, err, "keep changing", "a page that never holds still is an error and not a wrong layout")
}

// PP-40: a page without sections before and after its monitors are read can still have had some then
func TestStatusPageService_ReadsNoMonitorsOfASaveThatWasUndone(t *testing.T) {
	h := newHarness(t)
	ctx := context.Background()
	kept, passing := h.monitor(t), h.monitor(t)
	page := h.create(t, status_page.CreateStatusPageDTO{Slug: "public", MonitorIDs: []string{kept}})
	saveOnce := func(monitorIDs []string, sections []status_page.StatusPageSectionDTO) func(int) {
		return func(read int) {
			if read == 1 {
				_, err := h.svc.Update(ctx, h.ws, page.ID, &status_page.UpdateStatusPageDTO{MonitorIDs: &monitorIDs, Sections: &sections})
				require.NoError(t, err)
			}
		}
	}
	monitors := &monitorsReadDuringSaves{
		Service: h.monitors,
		save:    saveOnce([]string{}, []status_page.StatusPageSectionDTO{{Name: "Web", MonitorIDs: []string{passing, kept}}}),
		undo:    saveOnce([]string{kept}, []status_page.StatusPageSectionDTO{}),
	}
	reader := status_page.NewService(status_page.NewSQLRepository(h.db), nil, monitors, h.domains, zap.NewNop().Sugar())

	read, err := reader.FindByIDWithMonitors(ctx, h.ws, page.ID)
	require.NoError(t, err)
	assert.Empty(t, read.Sections)
	assert.Equal(t, []string{kept}, read.MonitorIDs)
	assert.Equal(t, 2, monitors.read)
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
