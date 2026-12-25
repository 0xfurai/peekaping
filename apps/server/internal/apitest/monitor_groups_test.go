package apitest

import (
	"net/http"
	"testing"
	"time"

	"peekaping/internal/config"
	"peekaping/internal/limits"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// PP-40: monitor groups

const groupsPath = "/api/v1/monitor-groups"

// group is a monitor group as the API answers it
type group struct {
	ID                  string    `json:"id"`
	Name                string    `json:"name"`
	ParentID            string    `json:"parent_id"`
	Position            int       `json:"position"`
	Status              *int      `json:"status"`
	MonitorCount        int       `json:"monitor_count"`
	RunningMonitorCount int       `json:"running_monitor_count"`
	CreatedAt           time.Time `json:"created_at"`
	UpdatedAt           time.Time `json:"updated_at"`
}

// createGroup creates a group in the parent, at the top level when parent is empty. It waits a
// moment first, so that two groups never share a creation time.
func (a *app) createGroup(t *testing.T, name, parent string) group {
	t.Helper()
	time.Sleep(2 * time.Millisecond)
	body := map[string]any{"name": name}
	if parent != "" {
		body["parent_id"] = parent
	}
	return decode[group](t, a.request(t, http.MethodPost, groupsPath, body, a.asAdmin), http.StatusCreated)
}

func (a *app) group(t *testing.T, id string) group {
	t.Helper()
	return decode[group](t, a.request(t, http.MethodGet, groupsPath+"/"+id, nil, a.asAdmin), http.StatusOK)
}

func (a *app) groups(t *testing.T) []group {
	t.Helper()
	return decode[[]group](t, a.request(t, http.MethodGet, groupsPath, nil, a.asAdmin), http.StatusOK)
}

// groupTree is each group's parent by name, "" at the top
func (a *app) groupTree(t *testing.T) map[string]string {
	t.Helper()
	all := a.groups(t)
	names := map[string]string{"": ""}
	for _, g := range all {
		names[g.ID] = g.Name
	}
	tree := map[string]string{}
	for _, g := range all {
		tree[g.Name] = names[g.ParentID]
	}
	return tree
}

func groupNames(groups []group) []string {
	names := make([]string, len(groups))
	for i, g := range groups {
		names[i] = g.Name
	}
	return names
}

// AC1: a group is created, renamed, moved into another and back to the top, and deleted
func TestMonitorGroups_AMemberCreatesRenamesMovesAndDeletesGroups(t *testing.T) {
	parallel(t)
	forEachDatabase(t, func(t *testing.T, a *app) {
		member := a.userIn(t, "member@example.com", a.firstWorkspace(t), "member")

		prod := decode[group](t, a.request(t, http.MethodPost, groupsPath, map[string]any{"name": "Prod"}, member), http.StatusCreated)
		assert.NotEmpty(t, prod.ID)
		assert.Equal(t, "Prod", prod.Name)
		assert.Empty(t, prod.ParentID)
		assert.Zero(t, prod.Position)
		assert.Nil(t, prod.Status)
		time.Sleep(2 * time.Millisecond)
		web := a.createGroup(t, "Web", prod.ID)
		assert.Equal(t, prod.ID, web.ParentID)
		eu := a.createGroup(t, "EU", "")
		assert.Equal(t, []string{"EU", "Web", "Prod"}, groupNames(a.groups(t)), "groups nobody placed come newest first")

		renamed := decode[group](t, a.request(t, http.MethodPatch, groupsPath+"/"+eu.ID, map[string]any{"name": "Europe"}, member), http.StatusOK)
		assert.Equal(t, "Europe", renamed.Name)
		assert.Empty(t, renamed.ParentID)

		moved := decode[group](t, a.request(t, http.MethodPatch, groupsPath+"/"+eu.ID, map[string]any{"parent_id": web.ID}, member), http.StatusOK)
		assert.Equal(t, web.ID, moved.ParentID)
		assert.Equal(t, "Europe", moved.Name, "an update without a name keeps it")
		assert.Equal(t, map[string]string{"Prod": "", "Web": "Prod", "Europe": "Web"}, a.groupTree(t))

		back := decode[group](t, a.request(t, http.MethodPatch, groupsPath+"/"+eu.ID, map[string]any{"parent_id": ""}, member), http.StatusOK)
		assert.Empty(t, back.ParentID, `"" is the top level`)

		w := a.request(t, http.MethodDelete, groupsPath+"/"+eu.ID, nil, member)
		require.Equal(t, http.StatusOK, w.Code, w.Body.String())
		assert.Equal(t, http.StatusNotFound, a.request(t, http.MethodGet, groupsPath+"/"+eu.ID, nil, member).Code)
		assert.Equal(t, []string{"Web", "Prod"}, groupNames(a.groups(t)))
	})
}

// AC1: a move that would put a group inside itself is refused, and changes nothing
func TestMonitorGroups_AGroupCantGoInsideItself(t *testing.T) {
	parallel(t)
	forEachDatabase(t, func(t *testing.T, a *app) {
		top := a.createGroup(t, "Top", "")
		middle := a.createGroup(t, "Middle", top.ID)
		bottom := a.createGroup(t, "Bottom", middle.ID)

		for _, parent := range []string{top.ID, middle.ID, bottom.ID} {
			w := a.request(t, http.MethodPatch, groupsPath+"/"+top.ID, map[string]any{"name": "Renamed", "parent_id": parent}, a.asAdmin)

			require.Equal(t, http.StatusBadRequest, w.Code, w.Body.String())
			assert.Contains(t, w.Body.String(), "A group can't be put inside itself")
		}
		assert.Equal(t, map[string]string{"Top": "", "Middle": "Top", "Bottom": "Middle"}, a.groupTree(t))
		assert.Equal(t, "Top", a.group(t, top.ID).Name)
	})
}

// AC1: a name is 1 to 150 characters and not blank, and a parent is a group of the workspace
func TestMonitorGroups_RefusedWrites(t *testing.T) {
	parallel(t)
	forEachDatabase(t, func(t *testing.T, a *app) {
		kept := a.createGroup(t, "Kept", "")
		long := make([]rune, 151)
		for i := range long {
			long[i] = 'é'
		}

		for name, body := range map[string]any{
			"no name":            map[string]any{},
			"an empty name":      map[string]any{"name": ""},
			"a blank name":       map[string]any{"name": "   "},
			"a long name":        map[string]any{"name": string(long)},
			"an unknown parent":  map[string]any{"name": "Child", "parent_id": uuid.NewString()},
			"a malformed parent": map[string]any{"name": "Child", "parent_id": "nope"},
			"a broken body":      "{",
		} {
			w := a.request(t, http.MethodPost, groupsPath, body, a.asAdmin)
			assert.Equal(t, http.StatusBadRequest, w.Code, name+" "+w.Body.String())
		}
		for name, body := range map[string]any{
			"an empty name":     map[string]any{"name": ""},
			"a blank name":      map[string]any{"name": " "},
			"a long name":       map[string]any{"name": string(long)},
			"an unknown parent": map[string]any{"parent_id": uuid.NewString()},
		} {
			w := a.request(t, http.MethodPatch, groupsPath+"/"+kept.ID, body, a.asAdmin)
			assert.Equal(t, http.StatusBadRequest, w.Code, name+" "+w.Body.String())
		}
		assert.Equal(t, []string{"Kept"}, groupNames(a.groups(t)))
		assert.Equal(t, string(long[:150]), a.createGroup(t, string(long[:150]), "").Name, "150 characters fit")

		unknown := uuid.NewString()
		for _, c := range []call{
			{"get", http.MethodGet, groupsPath + "/" + unknown, nil},
			{"update", http.MethodPatch, groupsPath + "/" + unknown, map[string]any{"name": "x"}},
			{"delete", http.MethodDelete, groupsPath + "/" + unknown, nil},
			{"get malformed", http.MethodGet, groupsPath + "/nope", nil},
			{"delete malformed", http.MethodDelete, groupsPath + "/nope", nil},
		} {
			assert.Equal(t, http.StatusNotFound, a.request(t, c.method, c.path, c.body, a.asAdmin).Code, c.name)
		}
	})
}

// groupedMonitor is the part of a monitor the group tests read
type groupedMonitor struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	GroupID   string    `json:"group_id"`
	Position  int       `json:"position"`
	Active    bool      `json:"active"`
	UpdatedAt time.Time `json:"updated_at"`
}

// createMonitorIn creates an active push monitor in the group, none when it is empty. It waits a
// moment first, so that two monitors never share a creation time.
func (a *app) createMonitorIn(t *testing.T, name, groupID string) string {
	t.Helper()
	time.Sleep(2 * time.Millisecond)
	body := pushMonitorBody(name, "token-"+name)
	if groupID != "" {
		body["group_id"] = groupID
	}
	return decode[created](t, a.request(t, http.MethodPost, monitorsPath, body, a.asAdmin), http.StatusCreated).ID
}

func (a *app) groupedMonitor(t *testing.T, id string) groupedMonitor {
	t.Helper()
	return decode[groupedMonitor](t, a.request(t, http.MethodGet, monitorsPath+"/"+id, nil, a.asAdmin), http.StatusOK)
}

// monitorNames are the names of the monitors the list answers for the query, in its order
func (a *app) monitorNames(t *testing.T, query string) []string {
	t.Helper()
	listed := decode[[]groupedMonitor](t, a.request(t, http.MethodGet, monitorsPath+query, nil, a.asAdmin), http.StatusOK)
	names := make([]string, len(listed))
	for i, m := range listed {
		names[i] = m.Name
	}
	return names
}

// AC2: a monitor is in one group or none, and the list can be narrowed to either
func TestMonitorGroups_AMonitorIsInOneGroupOrNone(t *testing.T) {
	parallel(t)
	forEachDatabase(t, func(t *testing.T, a *app) {
		prod := a.createGroup(t, "Prod", "")
		web := a.createGroup(t, "Web", prod.ID)

		loose := a.createMonitorIn(t, "Loose", "")
		api := a.createMonitorIn(t, "Api", prod.ID)
		a.createMonitorIn(t, "Site", web.ID)

		assert.Empty(t, a.groupedMonitor(t, loose).GroupID)
		assert.Zero(t, a.groupedMonitor(t, loose).Position)
		assert.Equal(t, prod.ID, a.groupedMonitor(t, api).GroupID)
		assert.Equal(t, []string{"Api"}, a.monitorNames(t, "?group_id="+prod.ID), "direct members only")
		assert.Equal(t, []string{"Loose"}, a.monitorNames(t, "?group_id=none"))
		assert.Equal(t, []string{"Site", "Api", "Loose"}, a.monitorNames(t, ""), "without the filter the list is newest first")
		assert.Empty(t, a.monitorNames(t, "?group_id="+uuid.NewString()))
		assert.Empty(t, a.monitorNames(t, "?group_id=nope"))

		decode[groupedMonitor](t, a.request(t, http.MethodPatch, monitorsPath+"/"+api, map[string]any{"group_id": web.ID}, a.asAdmin), http.StatusOK)
		assert.Equal(t, web.ID, a.groupedMonitor(t, api).GroupID)
		assert.Empty(t, a.monitorNames(t, "?group_id="+prod.ID))
		decode[groupedMonitor](t, a.request(t, http.MethodPatch, monitorsPath+"/"+api, map[string]any{"group_id": ""}, a.asAdmin), http.StatusOK)
		assert.Empty(t, a.groupedMonitor(t, api).GroupID, `"" is no group`)
	})
}

// AC10: an update that doesn't name a group leaves the monitor where it is
func TestMonitorGroups_AnUpdateThatNamesNoGroupLeavesTheMonitorWhereItIs(t *testing.T) {
	parallel(t)
	forEachDatabase(t, func(t *testing.T, a *app) {
		prod := a.createGroup(t, "Prod", "")
		web := a.createGroup(t, "Web", "")
		id := a.createMonitorIn(t, "Api", prod.ID)

		put := decode[groupedMonitor](t, a.request(t, http.MethodPut, monitorsPath+"/"+id, pushMonitorBody("Renamed", "token-Api"), a.asAdmin), http.StatusOK)
		assert.Equal(t, prod.ID, put.GroupID, "a full update without group_id")
		assert.Equal(t, "Renamed", put.Name)
		patched := decode[groupedMonitor](t, a.request(t, http.MethodPatch, monitorsPath+"/"+id, map[string]any{"name": "Api"}, a.asAdmin), http.StatusOK)
		assert.Equal(t, prod.ID, patched.GroupID, "a partial update without group_id")

		moved := decode[groupedMonitor](t, a.request(t, http.MethodPut, monitorsPath+"/"+id, with(pushMonitorBody("Api", "token-Api"), "group_id", web.ID), a.asAdmin), http.StatusOK)
		assert.Equal(t, web.ID, moved.GroupID)
		out := decode[groupedMonitor](t, a.request(t, http.MethodPut, monitorsPath+"/"+id, with(pushMonitorBody("Api", "token-Api"), "group_id", ""), a.asAdmin), http.StatusOK)
		assert.Empty(t, out.GroupID)
		assert.Empty(t, a.groupedMonitor(t, id).GroupID)
	})
}

// A monitor's group is one of its workspace's, and a refused write changes nothing
func TestMonitorGroups_AMonitorTakesNoUnknownGroup(t *testing.T) {
	parallel(t)
	forEachDatabase(t, func(t *testing.T, a *app) {
		prod := a.createGroup(t, "Prod", "")
		id := a.createMonitorIn(t, "Api", prod.ID)
		second := a.createWorkspace(t, "Second")
		other := a.userIn(t, "other@example.com", second, "owner")
		theirs := decode[group](t, a.request(t, http.MethodPost, groupsPath, map[string]any{"name": "Theirs"}, other), http.StatusCreated)

		for _, unknown := range []string{uuid.NewString(), "nope", theirs.ID} {
			for _, c := range []call{
				{"create", http.MethodPost, monitorsPath, with(pushMonitorBody("Doomed", "doomed"), "group_id", unknown)},
				{"put", http.MethodPut, monitorsPath + "/" + id, with(pushMonitorBody("Doomed", "token-Api"), "group_id", unknown)},
				{"patch", http.MethodPatch, monitorsPath + "/" + id, map[string]any{"name": "Doomed", "group_id": unknown}},
			} {
				w := a.request(t, c.method, c.path, c.body, a.asAdmin)

				require.Equal(t, http.StatusBadRequest, w.Code, c.name+" "+w.Body.String())
				assert.Contains(t, w.Body.String(), "Monitor group not found", c.name)
			}
		}
		assert.Equal(t, []string{"Api"}, a.monitorNames(t, ""))
		assert.Equal(t, prod.ID, a.groupedMonitor(t, id).GroupID)
	})
}

// AC2: deleting a group deletes no monitor: its monitors and inner groups move up one level
func TestMonitorGroups_DeletingAGroupMovesItsContentUpOneLevel(t *testing.T) {
	parallel(t)
	forEachDatabase(t, func(t *testing.T, a *app) {
		top := a.createGroup(t, "Top", "")
		gone := a.createGroup(t, "Gone", top.ID)
		a.createGroup(t, "Stays", top.ID)
		older := a.createGroup(t, "Older inner", gone.ID)
		a.createGroup(t, "Newer inner", gone.ID)
		deepest := a.createGroup(t, "Deepest", older.ID)
		a.createMonitorIn(t, "Sibling", top.ID)
		first := a.createMonitorIn(t, "First", gone.ID)
		a.createMonitorIn(t, "Second", gone.ID)

		w := a.request(t, http.MethodDelete, groupsPath+"/"+gone.ID, nil, a.asAdmin)

		require.Equal(t, http.StatusOK, w.Code, w.Body.String())
		assert.Equal(t, map[string]string{"Top": "", "Stays": "Top", "Older inner": "Top", "Newer inner": "Top", "Deepest": "Older inner"}, a.groupTree(t))
		assert.Equal(t, older.ID, a.group(t, deepest.ID).ParentID)
		assert.Equal(t, top.ID, a.groupedMonitor(t, first).GroupID)
		assert.Equal(t, []string{"Sibling", "Second", "First"}, a.monitorNames(t, "?group_id="+top.ID), "after the parent's own, in their order")
		var inTop []string
		for _, g := range a.groups(t) {
			if g.ParentID == top.ID {
				inTop = append(inTop, g.Name)
			}
		}
		assert.Equal(t, []string{"Stays", "Newer inner", "Older inner"}, inTop, "after the parent's own, in their order")

		// at the top level the content becomes ungrouped
		w = a.request(t, http.MethodDelete, groupsPath+"/"+top.ID, nil, a.asAdmin)
		require.Equal(t, http.StatusOK, w.Code, w.Body.String())
		assert.Empty(t, a.groupedMonitor(t, first).GroupID)
		assert.Len(t, a.monitorNames(t, "?group_id=none"), 3)
		assert.Equal(t, "", a.groupTree(t)["Older inner"])
	})
}

// The statuses, as the API numbers them
const (
	statusDown        = 0
	statusUp          = 1
	statusPending     = 2
	statusMaintenance = 3
)

func (a *app) setStatus(t *testing.T, monitorID string, status int) {
	t.Helper()
	w := a.request(t, http.MethodPatch, monitorsPath+"/"+monitorID, map[string]any{"status": status}, a.asAdmin)
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
}

// assertGroup checks what a group shows, read by its ID and in the list
func (a *app) assertGroup(t *testing.T, id string, status *int, monitors, running int, msg string) {
	t.Helper()
	got := []group{a.group(t, id)}
	for _, g := range a.groups(t) {
		if g.ID == id {
			got = append(got, g)
		}
	}
	require.Len(t, got, 2, msg)
	for _, g := range got {
		assert.Equal(t, status, g.Status, "status: "+msg)
		assert.Equal(t, monitors, g.MonitorCount, "monitor_count: "+msg)
		assert.Equal(t, running, g.RunningMonitorCount, "running_monitor_count: "+msg)
	}
}

func shows(status int) *int { return &status }

// AC3: a group shows the worst status among its running monitors, inner groups included
func TestMonitorGroups_AGroupShowsTheWorstStatusOfItsRunningMonitors(t *testing.T) {
	parallel(t)
	forEachDatabase(t, func(t *testing.T, a *app) {
		prod := a.createGroup(t, "Prod", "")
		web := a.createGroup(t, "Web", prod.ID)
		empty := a.createGroup(t, "Empty", "")
		a.assertGroup(t, prod.ID, nil, 0, 0, "no monitor")

		up := a.createMonitorIn(t, "Fine", prod.ID)
		a.setStatus(t, up, statusUp)
		a.assertGroup(t, prod.ID, shows(statusUp), 1, 1, "Up")

		maintained := a.createMonitorIn(t, "Maintained", web.ID)
		a.setStatus(t, maintained, statusMaintenance)
		a.assertGroup(t, prod.ID, shows(statusMaintenance), 2, 2, "Maintenance is worse than Up")
		a.assertGroup(t, web.ID, shows(statusMaintenance), 1, 1, "the inner group's own")

		pending := a.createMonitorIn(t, "Pending", web.ID)
		a.assertGroup(t, prod.ID, shows(statusPending), 3, 3, "Pending is worse than Maintenance")

		down := a.createMonitorIn(t, "Broken", web.ID)
		a.setStatus(t, down, statusDown)
		a.assertGroup(t, prod.ID, shows(statusDown), 4, 4, "Down is worse than Pending")

		a.pauseMonitor(t, down)
		a.assertGroup(t, prod.ID, shows(statusPending), 4, 3, "a paused monitor doesn't count")
		a.pauseMonitor(t, up)
		a.pauseMonitor(t, maintained)
		a.pauseMonitor(t, pending)
		a.assertGroup(t, prod.ID, nil, 4, 0, "no running monitor")
		a.assertGroup(t, empty.ID, nil, 0, 0, "an empty group")
	})
}

// AC3: a monitor of a type that is off, or past the workspace's limit, doesn't run
func TestMonitorGroups_AMonitorThatDoesNotRunDoesNotCount(t *testing.T) {
	parallel(t)
	forEachDatabaseWith(t, []func(*config.Config){withDisabledMonitorTypes("docker")}, func(t *testing.T, a *app) {
		prod := a.createGroup(t, "Prod", "")
		older := a.createMonitorIn(t, "Older", prod.ID)
		a.setStatus(t, older, statusUp)
		time.Sleep(2 * time.Millisecond)
		newer := a.createMonitorIn(t, "Newer", prod.ID)
		a.setStatus(t, newer, statusDown)
		docker := a.storeMonitor(t, "Containers", "docker", dockerMonitorConfig, "")
		decode[groupedMonitor](t, a.request(t, http.MethodPatch, monitorsPath+"/"+docker, map[string]any{"group_id": prod.ID}, a.asAdmin), http.StatusOK)
		a.assertGroup(t, prod.ID, shows(statusDown), 3, 2, "the docker monitor is Pending and off")

		a.setOwnLimits(t, a.firstWorkspace(t), &limits.Limits{Monitors: limitOf(1)})

		a.assertGroup(t, prod.ID, shows(statusUp), 3, 1, "the newer monitor is past the limit")
	})
}

// heardUpdates collects the ids of the monitors the scheduler is told were updated
func (a *app) heardUpdates(t *testing.T) *updates {
	t.Helper()
	heard := &updates{}
	a.schedulerSource(t).Watch(func(string) {}, heard.add, func(string) {})
	return heard
}

func (a *app) active(t *testing.T, ids ...string) []bool {
	t.Helper()
	active := make([]bool, len(ids))
	for i, id := range ids {
		active[i] = a.groupedMonitor(t, id).Active
	}
	return active
}

// AC4: pausing or resuming a group pauses or resumes every monitor inside it, inner groups too
func TestMonitorGroups_PauseAndResumeReachEveryMonitorInside(t *testing.T) {
	parallel(t)
	forEachDatabase(t, func(t *testing.T, a *app) {
		member := a.userIn(t, "member@example.com", a.firstWorkspace(t), "member")
		prod := a.createGroup(t, "Prod", "")
		web := a.createGroup(t, "Web", prod.ID)
		api := a.createMonitorIn(t, "Api", prod.ID)
		site := a.createMonitorIn(t, "Site", web.ID)
		paused := a.createMonitorIn(t, "Paused", prod.ID)
		loose := a.createMonitorIn(t, "Loose", "")
		a.pauseMonitor(t, paused)
		pausedAt := a.groupedMonitor(t, paused).UpdatedAt
		heard := a.heardUpdates(t)
		told := func(want ...string) {
			t.Helper()
			require.Eventually(t, func() bool { return len(heard.seen()) >= len(want) }, 5*time.Second, 5*time.Millisecond)
			time.Sleep(20 * time.Millisecond)
			assert.ElementsMatch(t, want, heard.seen(), "the monitors that changed, and no other")
			heard.reset()
		}

		got := decode[group](t, a.request(t, http.MethodPost, groupsPath+"/"+prod.ID+"/pause", nil, member), http.StatusOK)

		assert.Equal(t, prod.ID, got.ID)
		assert.Nil(t, got.Status)
		assert.Equal(t, 3, got.MonitorCount)
		assert.Zero(t, got.RunningMonitorCount)
		assert.Equal(t, []bool{false, false, false, true}, a.active(t, api, site, paused, loose))
		assert.Equal(t, pausedAt, a.groupedMonitor(t, paused).UpdatedAt, "a monitor that was paused is left alone")
		told(api, site)

		got = decode[group](t, a.request(t, http.MethodPost, groupsPath+"/"+prod.ID+"/resume", nil, member), http.StatusOK)

		assert.Equal(t, 3, got.RunningMonitorCount)
		assert.Equal(t, []bool{true, true, true, true}, a.active(t, api, site, paused, loose))
		told(api, site, paused)
	})
}

// AC4: a resume that would pass the workspace's limit of active monitors is refused as a whole
func TestMonitorGroups_AResumeOverTheLimitChangesNothing(t *testing.T) {
	parallel(t)
	forEachDatabaseWith(t, []func(*config.Config){withMonitorLimit(3)}, func(t *testing.T, a *app) {
		prod := a.createGroup(t, "Prod", "")
		web := a.createGroup(t, "Web", prod.ID)
		var inside []string
		for _, m := range []struct{ name, group string }{{"Api", prod.ID}, {"Site", web.ID}, {"Docs", web.ID}} {
			id := a.createMonitorIn(t, m.name, m.group)
			a.pauseMonitor(t, id)
			inside = append(inside, id)
		}
		a.createMonitorIn(t, "Loose", "")
		a.createMonitorIn(t, "Other", "")
		heard := a.heardUpdates(t)

		w := a.request(t, http.MethodPost, groupsPath+"/"+prod.ID+"/resume", nil, a.asAdmin)

		assertLimitReached(t, w, "monitors", 3)
		assert.Equal(t, []bool{false, false, false}, a.active(t, inside...), "none is resumed, though there was room for one")
		time.Sleep(50 * time.Millisecond)
		assert.Empty(t, heard.seen(), "and nothing is told of a change that was not made")

		// with room for all three it resumes
		a.setOwnLimits(t, a.firstWorkspace(t), &limits.Limits{Monitors: limitOf(5)})
		decode[group](t, a.request(t, http.MethodPost, groupsPath+"/"+prod.ID+"/resume", nil, a.asAdmin), http.StatusOK)
		assert.Equal(t, []bool{true, true, true}, a.active(t, inside...))
	})
}

// moveInGroup moves the monitor into the group, before or after a neighbour when one is given
func (a *app) moveInGroup(t *testing.T, id, groupID string, neighbour ...string) groupedMonitor {
	t.Helper()
	body := map[string]any{"group_id": groupID}
	if len(neighbour) == 2 {
		body[neighbour[0]] = neighbour[1]
	}
	return decode[groupedMonitor](t, a.request(t, http.MethodPost, monitorsPath+"/"+id+"/move", body, a.asAdmin), http.StatusOK)
}

func (a *app) moveGroup(t *testing.T, id, parentID string, neighbour ...string) group {
	t.Helper()
	body := map[string]any{"parent_id": parentID}
	if len(neighbour) == 2 {
		body[neighbour[0]] = neighbour[1]
	}
	return decode[group](t, a.request(t, http.MethodPost, groupsPath+"/"+id+"/move", body, a.asAdmin), http.StatusOK)
}

// groupsIn are the names of the groups in the parent, in the list's order
func (a *app) groupsIn(t *testing.T, parentID string) []string {
	t.Helper()
	var names []string
	for _, g := range a.groups(t) {
		if g.ParentID == parentID {
			names = append(names, g.Name)
		}
	}
	return names
}

// AC6 and AC7: the order of a group's monitors is the workspace's, and newest first until someone
// reorders
func TestMonitorGroups_AMoveOrdersAGroupsMonitors(t *testing.T) {
	parallel(t)
	forEachDatabase(t, func(t *testing.T, a *app) {
		member := a.userIn(t, "member@example.com", a.firstWorkspace(t), "member")
		prod := a.createGroup(t, "Prod", "")
		one := a.createMonitorIn(t, "One", prod.ID)
		two := a.createMonitorIn(t, "Two", prod.ID)
		three := a.createMonitorIn(t, "Three", prod.ID)
		loose := a.createMonitorIn(t, "Loose", "")
		list := "?group_id=" + prod.ID
		require.Equal(t, []string{"Three", "Two", "One"}, a.monitorNames(t, list), "newest first")
		before := a.groupedMonitor(t, two)
		heard := a.heardUpdates(t)

		moved := a.moveInGroup(t, one, prod.ID)

		assert.Equal(t, 1, moved.Position, "with no neighbour it goes first")
		assert.Equal(t, []string{"One", "Three", "Two"}, a.monitorNames(t, list))
		a.moveInGroup(t, one, prod.ID, "after_id", three)
		assert.Equal(t, []string{"Three", "One", "Two"}, a.monitorNames(t, list))
		a.moveInGroup(t, two, prod.ID, "before_id", one)
		assert.Equal(t, []string{"Three", "Two", "One"}, a.monitorNames(t, list))
		assert.Equal(t, []int{1, 2, 3}, []int{a.groupedMonitor(t, three).Position, a.groupedMonitor(t, two).Position, a.groupedMonitor(t, one).Position})
		assert.Equal(t, before.UpdatedAt, a.groupedMonitor(t, two).UpdatedAt, "a move or renumber is not a save")

		// another group, and no group
		in := a.moveInGroup(t, loose, prod.ID, "after_id", two)
		assert.Equal(t, prod.ID, in.GroupID)
		assert.Equal(t, []string{"Three", "Two", "Loose", "One"}, a.monitorNames(t, list))
		out := a.moveInGroup(t, three, "")
		assert.Empty(t, out.GroupID)
		assert.Equal(t, []string{"Three"}, a.monitorNames(t, "?group_id=none"))

		// a new monitor comes first, and the list without a group is newest first as it was
		a.createMonitorIn(t, "Four", prod.ID)
		listed := decode[[]groupedMonitor](t, a.request(t, http.MethodGet, monitorsPath+list, nil, member), http.StatusOK)
		require.Len(t, listed, 4)
		assert.Equal(t, "Four", listed[0].Name, "the order is every member's")
		assert.Equal(t, []string{"Four", "Loose", "Three", "Two", "One"}, a.monitorNames(t, ""))
		time.Sleep(50 * time.Millisecond)
		assert.Len(t, heard.seen(), 0, "a move publishes nothing")
	})
}

// AC6: groups are ordered among those of one parent
func TestMonitorGroups_AMoveOrdersGroups(t *testing.T) {
	parallel(t)
	forEachDatabase(t, func(t *testing.T, a *app) {
		one := a.createGroup(t, "One", "")
		two := a.createGroup(t, "Two", "")
		three := a.createGroup(t, "Three", "")
		require.Equal(t, []string{"Three", "Two", "One"}, a.groupsIn(t, ""))

		assert.Equal(t, 1, a.moveGroup(t, one.ID, "").Position)
		assert.Equal(t, []string{"One", "Three", "Two"}, a.groupsIn(t, ""))
		a.moveGroup(t, one.ID, "", "after_id", three.ID)
		assert.Equal(t, []string{"Three", "One", "Two"}, a.groupsIn(t, ""))
		a.moveGroup(t, two.ID, "", "before_id", one.ID)
		assert.Equal(t, []string{"Three", "Two", "One"}, a.groupsIn(t, ""))

		moved := a.moveGroup(t, two.ID, three.ID)
		assert.Equal(t, three.ID, moved.ParentID)
		a.moveGroup(t, one.ID, three.ID, "after_id", two.ID)
		assert.Equal(t, []string{"Two", "One"}, a.groupsIn(t, three.ID))
		assert.Equal(t, []string{"Three"}, a.groupsIn(t, ""))

		w := a.request(t, http.MethodPost, groupsPath+"/"+three.ID+"/move", map[string]any{"parent_id": one.ID}, a.asAdmin)
		require.Equal(t, http.StatusBadRequest, w.Code, w.Body.String())
		assert.Contains(t, w.Body.String(), "A group can't be put inside itself")
		assert.Equal(t, []string{"Three"}, a.groupsIn(t, ""))
	})
}

// A move that names no container, two neighbours, or a neighbour that isn't there is refused
func TestMonitorGroups_RefusedMoves(t *testing.T) {
	parallel(t)
	forEachDatabase(t, func(t *testing.T, a *app) {
		prod := a.createGroup(t, "Prod", "")
		other := a.createGroup(t, "Other", "")
		inner := a.createGroup(t, "Inner", prod.ID)
		one := a.createMonitorIn(t, "One", prod.ID)
		two := a.createMonitorIn(t, "Two", prod.ID)
		loose := a.createMonitorIn(t, "Loose", "")
		unknown := uuid.NewString()

		for name, body := range map[string]map[string]any{
			"no group_id":              {},
			"an unknown group":         {"group_id": unknown},
			"both neighbours":          {"group_id": prod.ID, "before_id": two, "after_id": two},
			"a neighbour not in there": {"group_id": prod.ID, "after_id": loose},
			"an unknown neighbour":     {"group_id": prod.ID, "before_id": unknown},
			"the monitor itself":       {"group_id": prod.ID, "after_id": one},
		} {
			w := a.request(t, http.MethodPost, monitorsPath+"/"+one+"/move", body, a.asAdmin)
			assert.Equal(t, http.StatusBadRequest, w.Code, name+" "+w.Body.String())
		}
		for name, body := range map[string]map[string]any{
			"no parent_id":             {},
			"an unknown parent":        {"parent_id": unknown},
			"both neighbours":          {"parent_id": "", "before_id": prod.ID, "after_id": prod.ID},
			"a neighbour not in there": {"parent_id": "", "after_id": inner.ID},
			"an unknown neighbour":     {"parent_id": "", "before_id": unknown},
		} {
			w := a.request(t, http.MethodPost, groupsPath+"/"+other.ID+"/move", body, a.asAdmin)
			assert.Equal(t, http.StatusBadRequest, w.Code, name+" "+w.Body.String())
		}
		assert.Equal(t, http.StatusNotFound, a.request(t, http.MethodPost, monitorsPath+"/"+unknown+"/move", map[string]any{"group_id": ""}, a.asAdmin).Code)
		assert.Equal(t, http.StatusNotFound, a.request(t, http.MethodPost, groupsPath+"/"+unknown+"/move", map[string]any{"parent_id": ""}, a.asAdmin).Code)
		assert.Equal(t, []string{"Two", "One"}, a.monitorNames(t, "?group_id="+prod.ID), "nothing moved")
		assert.Zero(t, a.groupedMonitor(t, two).Position)
		assert.Equal(t, []string{"Other", "Prod"}, a.groupsIn(t, ""))
	})
}
