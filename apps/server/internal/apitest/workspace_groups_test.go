package apitest

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"peekaping/internal/config"
	"peekaping/internal/modules/workspaceport"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// PP-40: the workspace export and import keep monitor groups and the order a user gave

// groupedWorkspace is a workspace with "Zeta" at the top, "Alpha" inside it, "Beta" after "Zeta", two
// ordered monitors in "Alpha" and one outside every group. The names put a child before its parent
// in the file, which is ordered by name.
func (a *app) groupedWorkspace(t *testing.T) importTarget {
	t.Helper()
	source := a.emptyWorkspace(t, "Source", "source-owner@example.com")
	post := func(path string, body map[string]any, status int) string {
		time.Sleep(2 * time.Millisecond)
		return decode[created](t, a.request(t, http.MethodPost, path, body, source.owner), status).ID
	}
	zeta := post(groupsPath, map[string]any{"name": "Zeta"}, http.StatusCreated)
	alpha := post(groupsPath, map[string]any{"name": "Alpha", "parent_id": zeta}, http.StatusCreated)
	beta := post(groupsPath, map[string]any{"name": "Beta"}, http.StatusCreated)
	first := post(monitorsPath, with(pushMonitorBody("First", "token-first"), "group_id", alpha), http.StatusCreated)
	post(monitorsPath, with(pushMonitorBody("Second", "token-second"), "group_id", alpha), http.StatusCreated)
	post(monitorsPath, pushMonitorBody("Loose", "token-loose"), http.StatusCreated)
	move := func(path string, body map[string]any) {
		res := a.request(t, http.MethodPost, path+"/move", body, source.owner)
		require.Equal(t, http.StatusOK, res.Code, res.Body.String())
	}
	move(groupsPath+"/"+beta, map[string]any{"parent_id": "", "after_id": zeta})
	move(monitorsPath+"/"+first, map[string]any{"group_id": alpha})
	return source
}

// exportedGroups are the document's groups by name, each with its parent's name and its position
func exportedGroups(t *testing.T, doc workspaceport.Document) map[string][2]any {
	t.Helper()
	names := map[string]string{"": ""}
	for _, g := range doc.MonitorGroups {
		names[g.Ref] = g.Name
	}
	found := map[string][2]any{}
	for _, g := range doc.MonitorGroups {
		parent, ok := names[g.ParentRef]
		require.True(t, ok, "parent of %s is not in the file", g.Name)
		found[g.Name] = [2]any{parent, g.Position}
	}
	return found
}

// monitorPlaces are each monitor's group by name and its position
func monitorPlaces(t *testing.T, doc workspaceport.Document) map[string][2]any {
	t.Helper()
	names := map[string]string{"": ""}
	for _, g := range doc.MonitorGroups {
		names[g.Ref] = g.Name
	}
	found := map[string][2]any{}
	for _, m := range doc.Monitors {
		group, ok := names[m.GroupRef]
		require.True(t, ok, "group of %s is not in the file", m.Name)
		found[m.Name] = [2]any{group, m.Position}
	}
	return found
}

var seededGroups = map[string][2]any{"Zeta": {"", 1}, "Beta": {"", 2}, "Alpha": {"Zeta", 1}}

var seededPlaces = map[string][2]any{"First": {"Alpha", 1}, "Second": {"Alpha", 2}, "Loose": {"", 1}}

func TestWorkspaceExport_HoldsGroupsAndTheOrder(t *testing.T) {
	a := newAppWithAdmin(t)
	source := a.groupedWorkspace(t)

	doc := a.exportDocument(t, source.owner)

	assert.Equal(t, seededGroups, exportedGroups(t, doc))
	assert.Equal(t, seededPlaces, monitorPlaces(t, doc))
	require.Len(t, doc.MonitorGroups, 3)
	assert.Equal(t, "Alpha", doc.MonitorGroups[0].Name, "ordered by name as every array is")
	var raw struct {
		MonitorGroups []map[string]any `json:"monitorGroups"`
		Monitors      []map[string]any `json:"monitors"`
	}
	require.NoError(t, json.Unmarshal(a.exportAs(t, source.owner).Body.Bytes(), &raw))
	assert.NotContains(t, raw.MonitorGroups[1], "parentRef", "left out at the top level")
	assert.NotContains(t, raw.Monitors[1], "groupRef", "left out for an ungrouped monitor")
	assert.Equal(t, "Loose", raw.Monitors[1]["name"])
}

func TestWorkspaceImport_KeepsGroupsAndTheirOrder(t *testing.T) {
	forEachBackend(t, func(t *testing.T, backend func(*config.Config)) {
		a := newAppWithAdmin(t, backend)
		doc := a.exportDocument(t, a.groupedWorkspace(t).owner)
		target := a.emptyWorkspace(t, "Target", "target-owner@example.com")

		result := a.imported(t, doc, target.owner)

		assert.Equal(t, workspaceport.Created{MonitorGroups: 3, Monitors: 3}, result.Created)
		stored := a.exportDocument(t, target.owner)
		assert.Equal(t, seededGroups, exportedGroups(t, stored))
		assert.Equal(t, seededPlaces, monitorPlaces(t, stored))
		var alpha string
		for _, g := range stored.MonitorGroups {
			if g.Name == "Alpha" {
				alpha = g.Ref
			}
		}
		listed := decode[[]groupedMonitor](t, a.request(t, http.MethodGet, monitorsPath+"?group_id="+alpha, nil, target.owner), http.StatusOK)
		require.Len(t, listed, 2)
		assert.Equal(t, []string{"First", "Second"}, []string{listed[0].Name, listed[1].Name})
	})
}

// The file holds no creation times, so the places say what "newest first" was in the source
func TestWorkspaceImport_KeepsNewestFirstWhenNobodyPlacedAnything(t *testing.T) {
	a := newAppWithAdmin(t)
	a.createGroup(t, "Z oldest", "")
	a.createGroup(t, "A newest", "")
	a.createMonitorIn(t, "Z oldest", "")
	a.createMonitorIn(t, "A newest", "")
	target := a.emptyWorkspace(t, "Target", "target-owner@example.com")

	a.imported(t, a.exportDocument(t, a.asAdmin), target.owner)

	names := func(path string) []string {
		var found []string
		for _, record := range decode[[]struct{ Name string }](t, a.request(t, http.MethodGet, path, nil, target.owner), http.StatusOK) {
			found = append(found, record.Name)
		}
		return found
	}
	assert.Equal(t, []string{"A newest", "Z oldest"}, names(groupsPath))
	assert.Equal(t, []string{"A newest", "Z oldest"}, names(monitorsPath+"?group_id=none"))
}

// A file written before groups existed has no monitorGroups, groupRef or position
func TestWorkspaceImport_AFileFromBeforeGroupsImports(t *testing.T) {
	a := newAppWithAdmin(t)
	target := a.emptyWorkspace(t, "Target", "target-owner@example.com")
	doc := docOf()
	doc.Monitors = []workspaceport.Monitor{docPushMonitor("m-cron", "Cron", "cron-token")}
	encoded, err := json.Marshal(doc)
	require.NoError(t, err)
	var old map[string]any
	require.NoError(t, json.Unmarshal(encoded, &old))
	delete(old, "monitorGroups")
	delete(old["monitors"].([]any)[0].(map[string]any), "position")

	result := a.imported(t, old, target.owner)

	assert.Equal(t, workspaceport.Created{Monitors: 1}, result.Created)
	stored := a.exportDocument(t, target.owner)
	assert.Empty(t, stored.MonitorGroups)
	assert.Equal(t, map[string][2]any{"Cron": {"", 1}}, monitorPlaces(t, stored))
}

func TestWorkspaceImport_RefusesBrokenGroups(t *testing.T) {
	a := newAppWithAdmin(t)
	target := a.emptyWorkspace(t, "Target", "target-owner@example.com")
	doc := docOf()
	doc.MonitorGroups = []workspaceport.MonitorGroup{
		{Ref: "a", Name: "A", ParentRef: "b"},
		{Ref: "b", Name: "B", ParentRef: "a"},
		{Ref: "self", Name: "Self", ParentRef: "self"},
		{Ref: "orphan", Name: "Orphan", ParentRef: "gone"},
		{Ref: "blank", Name: "  "},
		{Ref: "long", Name: strings.Repeat("x", 151)},
		{Ref: "back", Name: "Back", Position: -1},
		{Ref: "far", Name: "Far", Position: 2_000_000_000},
		{Ref: "below", Name: "Below", ParentRef: "a"},
		{Ref: "twice", Name: "Once"},
		{Ref: "twice", Name: "Again"},
	}
	lost := docPushMonitor("m-lost", "Lost", "lost-token")
	lost.GroupRef = "gone"
	back := docPushMonitor("m-back", "Backwards", "back-token")
	back.Position = -1
	doc.Monitors = []workspaceport.Monitor{lost, back}

	found := problemMessages(a.refused(t, doc, target.owner))

	assertProblem(t, found, "monitorGroup", "a", "is inside itself")
	assertProblem(t, found, "monitorGroup", "self", "is inside itself")
	assertProblem(t, found, "monitorGroup", "orphan", `links to monitor group "gone"`)
	assertProblem(t, found, "monitorGroup", "blank", "name")
	assertProblem(t, found, "monitorGroup", "long", "Name fails max=150")
	assertProblem(t, found, "monitorGroup", "back", "position")
	assertProblem(t, found, "monitorGroup", "far", "position")
	assert.NotContains(t, found, "monitorGroup/below: is inside itself, through its parentRef", "only the groups of the loop are named")
	assertProblem(t, found, "monitorGroup", "twice", "ref is used by more than one")
	assertProblem(t, found, "monitor", "m-lost", `links to monitor group "gone"`)
	assertProblem(t, found, "monitor", "m-back", "position")
	stored := a.exportDocument(t, target.owner)
	assert.Empty(t, stored.MonitorGroups, "nothing is written")
	assert.Empty(t, stored.Monitors)
}
