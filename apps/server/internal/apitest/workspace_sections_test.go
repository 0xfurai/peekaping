package apitest

import (
	"encoding/json"
	"maps"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"peekaping/internal/config"
	"peekaping/internal/modules/workspaceport"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// PP-40: the workspace export and import keep a status page's sections and its monitors' order

// sectionedWorkspace is a workspace with a page whose order is Cherry, Apple outside any section,
// then Banana in "Second" (an order that is neither by name, by ID nor by age) and no one in "Empty"
func (a *app) sectionedWorkspace(t *testing.T) importTarget {
	t.Helper()
	source := a.emptyWorkspace(t, "Source", "source-owner@example.com")
	ids := map[string]string{}
	for _, name := range []string{"Apple", "Banana", "Cherry", "Damson"} {
		time.Sleep(2 * time.Millisecond)
		ids[name] = a.createMonitorAs(t, source.owner, name, "token-"+name)
	}
	body := map[string]any{
		"slug": "fruit", "title": "Fruit",
		"monitor_ids": []string{ids["Cherry"], ids["Apple"]},
		"sections":    sections(section("Second", ids["Damson"], ids["Banana"]), section("Empty")),
	}
	decode[created](t, a.request(t, http.MethodPost, statusPagesPath, body, source.owner), http.StatusCreated)
	return source
}

// exportedPage is the only page of the document: its monitors by name, and its sections as
// "name: monitor names"
func exportedPage(t *testing.T, doc workspaceport.Document) ([]string, []string) {
	t.Helper()
	require.Len(t, doc.StatusPages, 1)
	names := map[string]string{}
	for _, m := range doc.Monitors {
		names[m.Ref] = m.Name
	}
	described := []string{}
	for _, s := range doc.StatusPages[0].Sections {
		described = append(described, s.Name+": "+strings.Join(named(s.MonitorRefs, names), ","))
	}
	return named(doc.StatusPages[0].MonitorRefs, names), described
}

func TestWorkspaceImport_KeepsSectionsAndThePagesOrder(t *testing.T) {
	forEachBackend(t, func(t *testing.T, backend func(*config.Config)) {
		a := newAppWithAdmin(t, backend)
		source := a.sectionedWorkspace(t)

		doc := a.exportDocument(t, source.owner)

		monitors, described := exportedPage(t, doc)
		assert.Equal(t, []string{"Cherry", "Apple", "Damson", "Banana"}, monitors, "every monitor of the page, in page order")
		assert.Equal(t, []string{"Second: Damson,Banana", "Empty: "}, described)

		target := a.emptyWorkspace(t, "Target", "target-owner@example.com")
		result := a.imported(t, doc, target.owner)
		assert.Equal(t, 1, result.Created.StatusPages)

		monitors, described = exportedPage(t, a.exportDocument(t, target.owner))
		assert.Equal(t, []string{"Cherry", "Apple", "Damson", "Banana"}, monitors)
		assert.Equal(t, []string{"Second: Damson,Banana", "Empty: "}, described)
	})
}

// A file written before sections existed has no sections, and its page imports without any
func TestWorkspaceImport_AFileFromBeforeSectionsImports(t *testing.T) {
	a := newAppWithAdmin(t)
	target := a.emptyWorkspace(t, "Target", "target-owner@example.com")
	doc := docOf()
	doc.Monitors = []workspaceport.Monitor{docPushMonitor("m-a", "Apple", "a-token"), docPushMonitor("m-b", "Banana", "b-token")}
	doc.StatusPages = []workspaceport.StatusPage{docPage("p1", "old", "m-b", "m-a")}
	encoded, err := json.Marshal(doc)
	require.NoError(t, err)
	var old map[string]any
	require.NoError(t, json.Unmarshal(encoded, &old))
	delete(old["statusPages"].([]any)[0].(map[string]any), "sections")
	require.NotContains(t, old["statusPages"].([]any)[0], "sections")

	a.imported(t, old, target.owner)

	stored := a.exportDocument(t, target.owner)
	monitors, described := exportedPage(t, stored)
	assert.Equal(t, []string{"Banana", "Apple"}, monitors, "in the order of the file")
	assert.Empty(t, described)
	assert.NotNil(t, stored.StatusPages[0].Sections, "an export says there are none")
}

func TestWorkspaceImport_AMonitorLeftOutLeavesItsSection(t *testing.T) {
	a := newAppWithAdmin(t, withDisabledMonitorTypes("docker"))
	target := a.emptyWorkspace(t, "Target", "target-owner@example.com")
	doc := docOf()
	docker := docHTTPMonitor("m-docker", "Docker")
	docker.Type = "docker"
	doc.Monitors = []workspaceport.Monitor{docker, docPushMonitor("m-a", "Apple", "a-token"), docPushMonitor("m-b", "Banana", "b-token")}
	// Banana is in a section and not in monitorRefs: it is on the page all the same
	page := docPage("p1", "shop", "m-docker", "m-a")
	page.Sections = []workspaceport.StatusPageSection{{Name: "Mixed", MonitorRefs: []string{"m-docker", "m-b"}}}
	doc.StatusPages = []workspaceport.StatusPage{page}

	a.imported(t, doc, target.owner)

	monitors, described := exportedPage(t, a.exportDocument(t, target.owner))
	assert.Equal(t, []string{"Apple", "Banana"}, monitors)
	assert.Equal(t, []string{"Mixed: Banana"}, described)
}

func TestWorkspaceImport_RefusesBrokenSections(t *testing.T) {
	a := newAppWithAdmin(t)
	target := a.emptyWorkspace(t, "Target", "target-owner@example.com")
	doc := docOf()
	doc.Monitors = []workspaceport.Monitor{docPushMonitor("m-a", "Apple", "a-token")}
	broken := map[string][]workspaceport.StatusPageSection{
		"blank":   {{Name: "  "}},
		"long":    {{Name: strings.Repeat("x", 151)}},
		"lost":    {{Name: "Lost", MonitorRefs: []string{"gone"}}},
		"doubled": {{Name: "One", MonitorRefs: []string{"m-a"}}, {Name: "Two", MonitorRefs: []string{"m-a"}}},
		"twice":   {{Name: "One", MonitorRefs: []string{"m-a", "m-a"}}},
	}
	for _, ref := range slices.Sorted(maps.Keys(broken)) {
		page := docPage(ref, "slug-"+ref)
		page.Sections = broken[ref]
		doc.StatusPages = append(doc.StatusPages, page)
	}

	found := problemMessages(a.refused(t, doc, target.owner))

	assertProblem(t, found, "statusPage", "blank", "section 1 needs a name")
	assertProblem(t, found, "statusPage", "long", "section 1 needs a name")
	assertProblem(t, found, "statusPage", "lost", `links to monitor "gone"`)
	assertProblem(t, found, "statusPage", "doubled", "a monitor can be in one section only")
	assertProblem(t, found, "statusPage", "twice", "a monitor can be in one section only")
	stored := a.exportDocument(t, target.owner)
	assert.Empty(t, stored.StatusPages, "nothing is written")
	assert.Empty(t, stored.Monitors)
}
