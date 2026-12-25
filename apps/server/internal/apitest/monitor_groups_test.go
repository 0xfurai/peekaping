package apitest

import (
	"net/http"
	"testing"
	"time"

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
