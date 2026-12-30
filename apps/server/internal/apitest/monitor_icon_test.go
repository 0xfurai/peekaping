package apitest

import (
	"context"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/uptrace/bun"
)

type monitorWithIcon struct {
	ID   string `json:"id"`
	Icon string `json:"icon"`
}

func TestMonitorIcon_RoundTripsAndAppearsOnPublicPages(t *testing.T) {
	parallel(t)
	forEachDatabase(t, func(t *testing.T, a *app) {
		body := httpMonitorBody("Shop", "")
		create := a.request(t, http.MethodPost, monitorsPath, with(body, "icon", "🛒"), a.asAdmin)
		made := decode[monitorWithIcon](t, create, http.StatusCreated)
		assert.Equal(t, "🛒", made.Icon)
		a.createSectionedPage(t, "shop", map[string]any{"monitor_ids": []string{made.ID}})
		path := monitorsPath + "/" + made.ID
		for _, step := range []struct {
			method string
			body   map[string]any
			want   string
		}{
			{http.MethodPut, body, "🛒"},
			{http.MethodPatch, map[string]any{"name": "Renamed"}, "🛒"},
			{http.MethodPatch, map[string]any{"icon": "👩🏽‍💻"}, "👩🏽‍💻"},
			{http.MethodPut, with(body, "icon", "🛍️"), "🛍️"},
			{http.MethodPatch, map[string]any{"icon": ""}, ""},
			{http.MethodPut, with(body, "icon", "🌐"), "🌐"},
			{http.MethodPut, with(body, "icon", ""), ""},
		} {
			got := decode[monitorWithIcon](t, a.request(t, step.method, path, step.body, a.asAdmin), http.StatusOK)
			assert.Equal(t, step.want, got.Icon)
			list := decode[[]monitorWithIcon](t, a.request(t, http.MethodGet, monitorsPath, nil, a.asAdmin), http.StatusOK)
			require.Equal(t, []monitorWithIcon{got}, list)
			public := decode[[]monitorWithIcon](t, a.request(t, http.MethodGet, statusPagesPath+"/slug/shop/monitors", nil), http.StatusOK)
			assert.Equal(t, list, public)
		}
	})
}

// Run PATCH on a separate request after PUT has read the monitor but before its
// UPDATE reaches PostgreSQL. Mark the hook fired first so PATCH cannot reenter it.
type beforeMonitorUpdate struct {
	fired atomic.Bool
	patch func()
}

func (h *beforeMonitorUpdate) BeforeQuery(ctx context.Context, event *bun.QueryEvent) context.Context {
	if strings.HasPrefix(event.Query, `UPDATE "monitors"`) && h.fired.CompareAndSwap(false, true) {
		h.patch()
	}
	return ctx
}

func (*beforeMonitorUpdate) AfterQuery(context.Context, *bun.QueryEvent) {}

func TestMonitorIcon_PutWithoutIconKeepsConcurrentPatch(t *testing.T) {
	parallel(t)
	a := newPostgresApp(t)
	create := a.request(t, http.MethodPost, monitorsPath, with(httpMonitorBody("Shop", ""), "icon", "old"), a.asAdmin)
	path := monitorsPath + "/" + decode[monitorWithIcon](t, create, http.StatusCreated).ID
	hook := &beforeMonitorUpdate{patch: func() {
		patch := a.request(t, http.MethodPatch, path, map[string]any{"icon": "new"}, a.asAdmin)
		require.Equal(t, "new", decode[monitorWithIcon](t, patch, http.StatusOK).Icon)
	}}
	a.hookQueries(t, hook)

	put := a.request(t, http.MethodPut, path, httpMonitorBody("Renamed", ""), a.asAdmin)
	require.True(t, hook.fired.Load(), "PATCH ran before the PUT update")
	assert.Equal(t, "new", decode[monitorWithIcon](t, put, http.StatusOK).Icon)
	get := a.request(t, http.MethodGet, path, nil, a.asAdmin)
	assert.Equal(t, "new", decode[monitorWithIcon](t, get, http.StatusOK).Icon)
}

func TestMonitorIcon_RejectsInvalidValues(t *testing.T) {
	a := newAppWithAdmin(t)
	body := httpMonitorBody("Shop", "")
	plain := decode[monitorWithIcon](t, a.request(t, http.MethodPost, monitorsPath, body, a.asAdmin), http.StatusCreated)
	assert.Empty(t, plain.Icon)
	for _, invalid := range []string{strings.Repeat("🌐", 9), "a\x00b", "a\nb"} {
		for _, c := range []call{
			{"create", http.MethodPost, monitorsPath, with(body, "icon", invalid)},
			{"full update", http.MethodPut, monitorsPath + "/" + plain.ID, with(body, "icon", invalid)},
			{"partial update", http.MethodPatch, monitorsPath + "/" + plain.ID, map[string]any{"icon": invalid}},
		} {
			assert.Equal(t, http.StatusBadRequest, a.request(t, c.method, c.path, c.body, a.asAdmin).Code, c.name)
		}
	}
}

func TestMonitorIcon_ExportAndImport(t *testing.T) {
	a := newAppWithAdmin(t)
	target := a.emptyWorkspace(t, "Target", "target-owner@example.com")
	shop := docHTTPMonitor("m1", "Shop")
	shop.Icon = "🛒"
	a.imported(t, with0(docOf(), shop, docHTTPMonitor("m2", "Plain")), target.owner)

	exported := a.exportDocument(t, target.owner)
	assert.Equal(t, shop.Icon, monitorNamed(t, exported, "Shop").Icon)
	assert.Empty(t, monitorNamed(t, exported, "Plain").Icon)
}
