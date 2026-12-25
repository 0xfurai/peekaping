package apitest

import (
	"net/http"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type pageSection struct {
	ID         string   `json:"id"`
	Name       string   `json:"name"`
	MonitorIDs []string `json:"monitor_ids"`
}

type sectionedPage struct {
	Title      string        `json:"title"`
	MonitorIDs []string      `json:"monitor_ids"`
	Sections   []pageSection `json:"sections"`
}

// section is a section of a create or update body
func section(name string, monitorIDs ...string) map[string]any {
	return map[string]any{"name": name, "monitor_ids": append([]string{}, monitorIDs...)}
}

func sections(list ...map[string]any) []map[string]any { return append([]map[string]any{}, list...) }

func (a *app) createSectionedPage(t *testing.T, slug string, body map[string]any) string {
	t.Helper()
	body = with(with(with(body, "slug", slug), "title", "Status of "+slug), "published", true)
	return decode[created](t, a.request(t, http.MethodPost, statusPagesPath, body, a.asAdmin), http.StatusCreated).ID
}

func (a *app) patchPage(t *testing.T, id string, body map[string]any) {
	t.Helper()
	decode[any](t, a.request(t, http.MethodPatch, statusPagesPath+"/"+id, body, a.asAdmin), http.StatusOK)
}

func (a *app) sectionedPage(t *testing.T, id string) sectionedPage {
	t.Helper()
	return decode[sectionedPage](t, a.request(t, http.MethodGet, statusPagesPath+"/"+id, nil, a.asAdmin), http.StatusOK)
}

// layout is a page's sections as "name: monitor names", to compare without the sections' IDs
func layout(page sectionedPage, names map[string]string) []string {
	described := []string{}
	for _, s := range page.Sections {
		described = append(described, s.Name+": "+strings.Join(named(s.MonitorIDs, names), ","))
	}
	return described
}

func named(ids []string, names map[string]string) []string {
	out := []string{}
	for _, id := range ids {
		out = append(out, names[id])
	}
	return out
}

// pageMonitors creates a monitor of each name, and returns their IDs and the names by ID
func (a *app) pageMonitors(t *testing.T, names ...string) (map[string]string, map[string]string) {
	t.Helper()
	ids, byID := map[string]string{}, map[string]string{}
	for _, name := range names {
		id := a.createMonitor(t, "Monitor "+name, name+"-token")
		ids[name], byID[id] = id, name
	}
	return ids, byID
}

// assertPage holds the page to its monitors in display order and its sections
func (a *app) assertPage(t *testing.T, id string, names map[string]string, monitors []string, wantSections []string, msg ...any) {
	t.Helper()
	page := a.sectionedPage(t, id)
	assert.Equal(t, monitors, named(page.MonitorIDs, names), msg...)
	assert.Equal(t, wantSections, layout(page, names), msg...)
}

// PP-40: the order of monitor_ids is stored
func TestStatusPageSections_APageKeepsItsMonitorsOrder(t *testing.T) {
	parallel(t)
	forEachDatabase(t, func(t *testing.T, a *app) {
		m, names := a.pageMonitors(t, "a", "b", "c")
		id := a.createSectionedPage(t, "shop", map[string]any{"monitor_ids": []string{m["b"], m["a"], m["c"]}})
		a.assertPage(t, id, names, []string{"b", "a", "c"}, []string{}, "as created")

		a.patchPage(t, id, map[string]any{"monitor_ids": []string{m["c"], m["b"], m["a"]}})
		a.assertPage(t, id, names, []string{"c", "b", "a"}, []string{}, "as updated")

		a.patchPage(t, id, map[string]any{"title": "Renamed"})
		a.assertPage(t, id, names, []string{"c", "b", "a"}, []string{}, "an update with neither list changes nothing")
		assert.Contains(t, a.request(t, http.MethodGet, statusPagesPath+"/"+id, nil, a.asAdmin).Body.String(), `"sections":[]`)
	})
}

func TestStatusPageSections_APageHasNamedSectionsOfOrderedMonitors(t *testing.T) {
	parallel(t)
	forEachDatabase(t, func(t *testing.T, a *app) {
		m, names := a.pageMonitors(t, "a", "b", "c", "d", "e")
		id := a.createSectionedPage(t, "shop", map[string]any{
			"monitor_ids": []string{m["a"], m["b"], m["c"]},
			// d is in a section but not in monitor_ids: it is on the page all the same
			"sections": sections(section("Web", strings.ToUpper(m["c"])), section("Data", m["d"], m["a"]), section("Empty")),
		})

		a.assertPage(t, id, names, []string{"b", "c", "d", "a"}, []string{"Web: c", "Data: d,a", "Empty: "})
		page := a.sectionedPage(t, id)
		for _, s := range page.Sections {
			_, err := uuid.Parse(s.ID)
			assert.NoError(t, err, "a section has an ID")
		}
		assert.Contains(t, a.request(t, http.MethodGet, statusPagesPath+"/"+id, nil, a.asAdmin).Body.String(), `"name":"Empty","monitor_ids":[]`)

		// what a client read is what it can send back
		a.patchPage(t, id, map[string]any{"monitor_ids": page.MonitorIDs})
		a.assertPage(t, id, names, []string{"b", "c", "d", "a"}, []string{"Web: c", "Data: d,a", "Empty: "})
		assert.Equal(t, page.Sections, a.sectionedPage(t, id).Sections, "the sections are the same ones")

		// monitor_ids alone: the sections stay, c leaves the page and its section, e comes in outside any
		a.patchPage(t, id, map[string]any{"monitor_ids": []string{m["a"], m["e"], m["d"], m["b"]}})
		a.assertPage(t, id, names, []string{"e", "b", "a", "d"}, []string{"Web: ", "Data: a,d", "Empty: "}, "monitor_ids alone")

		// sections alone: they replace the old ones, the page keeps its monitors, and those in no
		// section any more stay outside, in the order they were shown
		a.patchPage(t, id, map[string]any{"sections": sections(section("Front", m["b"]), section("Back", m["c"]))})
		a.assertPage(t, id, names, []string{"e", "a", "d", "b", "c"}, []string{"Front: b", "Back: c"}, "sections alone")

		// both: the page holds exactly the union
		a.patchPage(t, id, map[string]any{"monitor_ids": []string{m["d"], m["a"]}, "sections": sections(section("Only", m["b"], m["a"]))})
		a.assertPage(t, id, names, []string{"d", "b", "a"}, []string{"Only: b,a"}, "both")

		a.patchPage(t, id, map[string]any{"title": "Renamed"})
		a.assertPage(t, id, names, []string{"d", "b", "a"}, []string{"Only: b,a"}, "neither")

		a.patchPage(t, id, map[string]any{"sections": sections()})
		a.assertPage(t, id, names, []string{"d", "b", "a"}, []string{}, "no sections left")

		a.patchPage(t, id, map[string]any{"monitor_ids": []string{}, "sections": sections(section("Kept", m["a"]))})
		a.assertPage(t, id, names, []string{"a"}, []string{"Kept: a"}, "a union with an empty list")
		require.Equal(t, http.StatusOK, a.request(t, http.MethodDelete, "/api/v1/monitors/"+m["a"], nil, a.asAdmin).Code)
		a.assertPage(t, id, names, []string{}, []string{"Kept: "}, "a deleted monitor leaves its section")

		require.Equal(t, http.StatusOK, a.request(t, http.MethodDelete, statusPagesPath+"/"+id, nil, a.asAdmin).Code)
	})
}

func TestStatusPageSections_RefusedSectionsWriteNothing(t *testing.T) {
	parallel(t)
	forEachDatabase(t, func(t *testing.T, a *app) {
		m, names := a.pageMonitors(t, "a", "b")
		id := a.createSectionedPage(t, "shop", map[string]any{"monitor_ids": []string{m["a"]}, "sections": sections(section("Web", m["b"]))})

		long := strings.Repeat("é", 151)
		refused := map[string][]map[string]any{
			"a monitor in two sections":        sections(section("One", m["a"]), section("Two", m["a"])),
			"a monitor in two sections, cased": sections(section("One", m["a"]), section("Two", strings.ToUpper(m["a"]))),
			"a monitor twice in a section":     sections(section("One", m["a"], m["a"])),
			"no name":                          sections(map[string]any{"monitor_ids": []string{}}),
			"an empty name":                    sections(section("")),
			"a blank name":                     sections(section(" \t ")),
			"a name of 151 characters":         sections(section(long)),
			"an unknown monitor":               sections(section("One", missingRecordID)),
			"a monitor ID that is no UUID":     sections(section("One", "not-a-uuid")),
		}
		for name, body := range refused {
			t.Run(name, func(t *testing.T) {
				create := a.request(t, http.MethodPost, statusPagesPath, map[string]any{"slug": "doomed", "title": "Doomed", "sections": body}, a.asAdmin)
				assert.Equal(t, http.StatusBadRequest, create.Code, create.Body.String())
				update := a.request(t, http.MethodPatch, statusPagesPath+"/"+id, map[string]any{"title": "Renamed", "sections": body}, a.asAdmin)
				assert.Equal(t, http.StatusBadRequest, update.Code, update.Body.String())
			})
		}

		// an unknown monitor in a section gets the answer monitor_ids gives
		inSection := a.request(t, http.MethodPatch, statusPagesPath+"/"+id, map[string]any{"sections": sections(section("One", missingRecordID))}, a.asAdmin)
		inList := a.request(t, http.MethodPatch, statusPagesPath+"/"+id, map[string]any{"monitor_ids": []string{missingRecordID}}, a.asAdmin)
		assert.JSONEq(t, inList.Body.String(), inSection.Body.String())

		assert.Equal(t, []string{id}, idsOfList(t, a.request(t, http.MethodGet, statusPagesPath, nil, a.asAdmin)), "no page is stored")
		assert.Equal(t, "Status of shop", a.sectionedPage(t, id).Title)
		a.assertPage(t, id, names, []string{"a", "b"}, []string{"Web: b"})

		a.patchPage(t, id, map[string]any{"sections": sections(section(strings.Repeat("é", 150)))})
		assert.Len(t, a.sectionedPage(t, id).Sections, 1, "150 characters is a name")
	})
}

func TestStatusPageSections_TheApiAcceptsMonitorIDsGivenTwice(t *testing.T) {
	a := newAppWithAdmin(t)
	m, names := a.pageMonitors(t, "a", "b")
	id := a.createSectionedPage(t, "shop", map[string]any{"monitor_ids": []string{m["a"], m["a"]}})
	a.assertPage(t, id, names, []string{"a"}, []string{})

	a.patchPage(t, id, map[string]any{"monitor_ids": []string{m["b"], m["a"], m["b"]}})
	a.assertPage(t, id, names, []string{"b", "a"}, []string{})
}

func TestStatusPageSections_ThePublicPageShowsThem(t *testing.T) {
	parallel(t)
	forEachDatabase(t, func(t *testing.T, a *app) {
		m, _ := a.pageMonitors(t, "a", "b", "c", "d")
		id := a.createSectionedPage(t, "shop", map[string]any{
			"domains":     []string{"status.shop.example"},
			"monitor_ids": []string{m["b"], m["a"]},
			"sections":    sections(section("Web", m["d"]), section("Data", m["c"])),
		})
		stored := a.sectionedPage(t, id)
		require.Len(t, stored.Sections, 2)
		want := []any{
			map[string]any{"id": stored.Sections[0].ID, "name": "Web"},
			map[string]any{"id": stored.Sections[1].ID, "name": "Data"},
		}
		pagePaths := []string{statusPagesPath + "/slug/shop", statusPagesPath + "/domain/status.shop.example"}
		for _, path := range pagePaths {
			page := decode[map[string]any](t, a.request(t, http.MethodGet, path, nil), http.StatusOK)
			assert.Equal(t, want, page["sections"], "%s: the sections in order, with nothing else of them", path)
			assert.Equal(t, "shop", page["slug"], path)
			assert.NotContains(t, page, "monitor_ids", path)
		}

		for _, path := range []string{statusPagesPath + "/slug/shop/monitors", statusPagesPath + "/slug/shop/monitors/homepage"} {
			monitors := decode[[]struct {
				ID        string  `json:"id"`
				SectionID *string `json:"section_id"`
			}](t, a.request(t, http.MethodGet, path, nil), http.StatusOK)
			shown := []string{}
			for _, monitor := range monitors {
				require.NotNil(t, monitor.SectionID, "every monitor says its section, or none")
				shown = append(shown, monitor.ID+" in "+*monitor.SectionID)
			}
			assert.Equal(t, []string{
				m["b"] + " in ", m["a"] + " in ",
				m["d"] + " in " + stored.Sections[0].ID,
				m["c"] + " in " + stored.Sections[1].ID,
			}, shown, path)
		}

		a.patchPage(t, id, map[string]any{"sections": sections()})
		for _, path := range pagePaths {
			assert.Contains(t, a.request(t, http.MethodGet, path, nil).Body.String(), `"sections":[]`, path)
		}
	})
}
