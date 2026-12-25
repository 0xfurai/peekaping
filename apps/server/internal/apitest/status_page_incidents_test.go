package apitest

import (
	"net/http"
	"strings"
	"sync"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// PP-420: incidents of a status page

const incidentsPath = statusPagesPath + "/incidents/"

type incident struct {
	ID         string  `json:"id"`
	Title      string  `json:"title"`
	Message    string  `json:"message"`
	Severity   string  `json:"severity"`
	ResolvedAt *string `json:"resolved_at"`
	CreatedAt  string  `json:"created_at"`
	UpdatedAt  string  `json:"updated_at"`
}

func (a *app) postIncident(t *testing.T, pageID string, body map[string]any) incident {
	t.Helper()
	return decode[incident](t, a.request(t, http.MethodPost, incidentsPath+pageID, body, a.asAdmin), http.StatusCreated)
}

func (a *app) patchIncident(t *testing.T, pageID, id string, body map[string]any) incident {
	t.Helper()
	return decode[incident](t, a.request(t, http.MethodPatch, incidentsPath+pageID+"/"+id, body, a.asAdmin), http.StatusOK)
}

func titles(incidents []incident) []string {
	out := []string{}
	for _, i := range incidents {
		out = append(out, i.Title)
	}
	return out
}

func (a *app) incidentTitles(t *testing.T, pageID string) []string {
	t.Helper()
	return titles(decode[[]incident](t, a.request(t, http.MethodGet, incidentsPath+pageID, nil, a.asAdmin), http.StatusOK))
}

// publicIncidents are the incidents a visitor reads at the slug and at the custom domain
func (a *app) publicIncidents(t *testing.T, slug, domain string) []incident {
	t.Helper()
	type page struct {
		Incidents []incident `json:"incidents"`
	}
	bySlug := decode[page](t, a.request(t, http.MethodGet, statusPagesPath+"/slug/"+slug, nil), http.StatusOK)
	byDomain := decode[page](t, a.request(t, http.MethodGet, statusPagesPath+"/domain/"+domain, nil), http.StatusOK)
	assert.Equal(t, bySlug, byDomain)
	return bySlug.Incidents
}

func TestStatusPageIncidents_VisitorsSeeTheOpenOnesNewestFirst(t *testing.T) {
	parallel(t)
	forEachDatabase(t, func(t *testing.T, a *app) {
		id := a.createSectionedPage(t, "shop", map[string]any{"domains": []string{"status.shop.example"}})
		public := func() []incident { return a.publicIncidents(t, "shop", "status.shop.example") }
		assert.Contains(t, a.request(t, http.MethodGet, statusPagesPath+"/slug/shop", nil).Body.String(), `"incidents":[]`)

		first := a.postIncident(t, id, map[string]any{"title": "  Slow checkout ", "message": "Line one\nLine two", "severity": "warning"})
		assert.Equal(t, "Slow checkout", first.Title)
		assert.Equal(t, "Line one\nLine two", first.Message)
		assert.Equal(t, "warning", first.Severity)
		assert.Nil(t, first.ResolvedAt)
		second := a.postIncident(t, id, map[string]any{"title": "Payments down"})
		assert.Equal(t, "info", second.Severity, "the default")
		assert.Equal(t, []string{"Payments down", "Slow checkout"}, titles(public()))

		// An edit keeps its place and what it doesn't name
		edited := a.patchIncident(t, id, first.ID, map[string]any{"severity": "critical"})
		assert.Equal(t, "critical", edited.Severity)
		assert.Equal(t, "Line one\nLine two", edited.Message)
		assert.Equal(t, []string{"Payments down", "Slow checkout"}, titles(public()))
		assert.NotContains(t, a.request(t, http.MethodGet, statusPagesPath+"/slug/shop", nil).Body.String(), "resolved_at")

		resolved := a.patchIncident(t, id, second.ID, map[string]any{"resolved": true})
		require.NotNil(t, resolved.ResolvedAt)
		assert.Equal(t, []string{"Slow checkout"}, titles(public()))
		assert.Equal(t, []string{"Slow checkout", "Payments down"}, a.incidentTitles(t, id), "a member sees the resolved ones last")
		again := a.patchIncident(t, id, second.ID, map[string]any{"resolved": true, "message": "Fixed"})
		require.NotNil(t, again.ResolvedAt)
		assert.Equal(t, (*resolved.ResolvedAt)[:23], (*again.ResolvedAt)[:23], "it was resolved then")

		a.patchIncident(t, id, second.ID, map[string]any{"resolved": false})
		assert.Equal(t, []string{"Payments down", "Slow checkout"}, titles(public()))

		decode[any](t, a.request(t, http.MethodDelete, incidentsPath+id+"/"+first.ID, nil, a.asAdmin), http.StatusOK)
		assert.Equal(t, []string{"Payments down"}, titles(public()))
		assert.Equal(t, []string{"Payments down"}, a.incidentTitles(t, id))
	})
}

func TestStatusPageIncidents_AnEditAtTheSameTimeKeepsTheResolution(t *testing.T) {
	parallel(t)
	forEachDatabase(t, func(t *testing.T, a *app) {
		id := a.createSectionedPage(t, "shop", nil)
		for range 20 {
			posted := a.postIncident(t, id, map[string]any{"title": "Payments down"})
			var both sync.WaitGroup
			for _, body := range []map[string]any{{"title": "Payments were down"}, {"resolved": true}} {
				both.Go(func() {
					assert.Equal(t, http.StatusOK, a.request(t, http.MethodPatch, incidentsPath+id+"/"+posted.ID, body, a.asAdmin).Code)
				})
			}
			both.Wait()
			after := a.patchIncident(t, id, posted.ID, map[string]any{})
			assert.Equal(t, "Payments were down", after.Title)
			assert.NotNil(t, after.ResolvedAt)
		}
	})
}

func TestStatusPageIncidents_AnInvalidOneIsRefused(t *testing.T) {
	a := newAppWithAdmin(t)
	id := a.createSectionedPage(t, "shop", nil)
	kept := a.postIncident(t, id, map[string]any{"title": strings.Repeat("é", 150), "message": strings.Repeat("é", 5000)})

	for name, body := range map[string]map[string]any{
		"a blank title":    {"title": "  "},
		"a long title":     {"title": strings.Repeat("x", 151)},
		"a long message":   {"title": "Title", "message": strings.Repeat("x", 5001)},
		"another severity": {"title": "Title", "severity": "fatal"},
	} {
		t.Run(name, func(t *testing.T) {
			assert.Equal(t, http.StatusBadRequest, a.request(t, http.MethodPost, incidentsPath+id, body, a.asAdmin).Code)
			assert.Equal(t, http.StatusBadRequest, a.request(t, http.MethodPatch, incidentsPath+id+"/"+kept.ID, body, a.asAdmin).Code)
		})
	}
	assert.Equal(t, http.StatusBadRequest, a.request(t, http.MethodPost, incidentsPath+id, map[string]any{"message": "No title"}, a.asAdmin).Code)
	assert.Equal(t, []string{kept.Title}, a.incidentTitles(t, id))
}

func TestStatusPageIncidents_BelongToTheirPage(t *testing.T) {
	parallel(t)
	forEachDatabase(t, func(t *testing.T, a *app) {
		shop, blog := a.createSectionedPage(t, "shop", nil), a.createSectionedPage(t, "blog", nil)
		posted := a.postIncident(t, shop, map[string]any{"title": "Payments down"})

		for _, path := range []string{blog + "/" + posted.ID, shop + "/" + uuid.NewString(), shop + "/not-an-id", uuid.NewString() + "/" + posted.ID} {
			assert.Equal(t, http.StatusNotFound, a.request(t, http.MethodPatch, incidentsPath+path, map[string]any{"resolved": true}, a.asAdmin).Code, path)
			assert.Equal(t, http.StatusNotFound, a.request(t, http.MethodDelete, incidentsPath+path, nil, a.asAdmin).Code, path)
		}
		assert.Equal(t, http.StatusUnauthorized, a.request(t, http.MethodGet, incidentsPath+shop, nil).Code)
		assert.Empty(t, a.incidentTitles(t, blog))
		assert.Equal(t, []string{"Payments down"}, a.incidentTitles(t, shop))

		// They go with their page
		decode[any](t, a.request(t, http.MethodDelete, statusPagesPath+"/"+shop, nil, a.asAdmin), http.StatusOK)
		assert.Equal(t, http.StatusNotFound, a.request(t, http.MethodGet, incidentsPath+shop, nil, a.asAdmin).Code)
	})
}
