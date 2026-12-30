package apitest

import (
	"net/http"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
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
