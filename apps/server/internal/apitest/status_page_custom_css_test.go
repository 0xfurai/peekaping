package apitest

import (
	"net/http"
	"testing"

	"peekaping/internal/modules/workspaceport"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// PP-419: custom CSS of a status page

type styledPage struct {
	Title     string `json:"title"`
	CustomCSS string `json:"custom_css"`
}

const pageCSS = ".status-page-title { color: red }"

func TestStatusPageCustomCSS_IsStoredAndPublic(t *testing.T) {
	parallel(t)
	forEachDatabase(t, func(t *testing.T, a *app) {
		id := a.createSectionedPage(t, "shop", map[string]any{"custom_css": pageCSS, "domains": []string{"status.shop.example"}})
		assertCSS := func(want string) {
			t.Helper()
			for _, path := range []string{statusPagesPath + "/slug/shop", statusPagesPath + "/domain/status.shop.example"} {
				assert.Equal(t, want, decode[styledPage](t, a.request(t, http.MethodGet, path, nil), http.StatusOK).CustomCSS, path)
			}
			stored := decode[styledPage](t, a.request(t, http.MethodGet, statusPagesPath+"/"+id, nil, a.asAdmin), http.StatusOK)
			assert.Equal(t, want, stored.CustomCSS)
		}
		assertCSS(pageCSS)

		a.patchPage(t, id, map[string]any{"title": "Renamed"})
		assertCSS(pageCSS)

		a.patchPage(t, id, map[string]any{"custom_css": "h1 { color: blue }"})
		assertCSS("h1 { color: blue }")

		a.patchPage(t, id, map[string]any{"custom_css": ""})
		assertCSS("")
	})
}

func TestStatusPageCustomCSS_ThatLoadsSomethingIsRefusedAndNothingIsWritten(t *testing.T) {
	a := newAppWithAdmin(t)
	const loads = `@import "https://example.com/a.css";`
	id := a.createSectionedPage(t, "shop", map[string]any{"custom_css": pageCSS})

	w := a.request(t, http.MethodPost, statusPagesPath, map[string]any{"slug": "other", "title": "Other", "custom_css": loads}, a.asAdmin)
	assert.Equal(t, http.StatusBadRequest, w.Code)
	assert.Contains(t, w.Body.String(), "remove @import")
	assert.Len(t, decode[[]created](t, a.request(t, http.MethodGet, statusPagesPath, nil, a.asAdmin), http.StatusOK), 1)

	w = a.request(t, http.MethodPatch, statusPagesPath+"/"+id, map[string]any{"title": "Renamed", "custom_css": loads}, a.asAdmin)
	assert.Equal(t, http.StatusBadRequest, w.Code)
	stored := decode[styledPage](t, a.request(t, http.MethodGet, statusPagesPath+"/"+id, nil, a.asAdmin), http.StatusOK)
	assert.Equal(t, styledPage{Title: "Status of shop", CustomCSS: pageCSS}, stored)
}

func TestWorkspaceImport_KeepsCustomCSSAndRefusesOneThatLoadsSomething(t *testing.T) {
	a := newAppWithAdmin(t)
	target := a.emptyWorkspace(t, "Target", "target-owner@example.com")
	page := docPage("p1", "shop")
	page.CustomCSS = "body { background: url(https://example.com/a.png) }"
	doc := docOf()
	doc.StatusPages = []workspaceport.StatusPage{page}

	assertProblem(t, problemMessages(a.refused(t, doc, target.owner)), "statusPage", "p1", "custom_css can't load anything")

	doc.StatusPages[0].CustomCSS = pageCSS
	a.imported(t, doc, target.owner)
	stored := a.exportDocument(t, target.owner)
	require.Len(t, stored.StatusPages, 1)
	assert.Equal(t, pageCSS, stored.StatusPages[0].CustomCSS)
}
