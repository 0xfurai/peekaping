package apitest

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"peekaping/internal/config"
	"peekaping/internal/kumaimport"
	"peekaping/internal/kumaimport/kumaimporthttp"
	"peekaping/internal/kumaimport/kumaimporttest"
	"peekaping/internal/modules/events"
	"peekaping/internal/modules/setting"
	"peekaping/internal/modules/shared"
	"peekaping/internal/modules/workspace"
	"peekaping/internal/modules/workspaceport"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// PP-39: an owner uploads the database of an Uptime Kuma install, sees what importing it would do,
// and imports it.

const kumaImportPath = "/api/v1/workspace/import/kuma"

func (a *app) importKuma(t *testing.T, file string, preview bool, creds ...credentials) *httpRecorder {
	t.Helper()
	path := kumaImportPath
	if preview {
		path += "?preview=true"
	}
	return a.request(t, http.MethodPost, path, file, append(creds, withHeader("Content-Type", "application/octet-stream"))...)
}

func (a *app) kumaReport(t *testing.T, file string, preview bool, creds ...credentials) kumaimporthttp.Report {
	t.Helper()
	res := a.importKuma(t, file, preview, creds...)
	require.Equal(t, http.StatusOK, res.Code, res.Body.String())
	var report kumaimporthttp.Report
	require.NoError(t, json.Unmarshal(res.Body.Bytes(), &report), res.Body.String())
	return report
}

func fileContent(t *testing.T, path string) string {
	t.Helper()
	content, err := os.ReadFile(path)
	require.NoError(t, err)
	return string(content)
}

// seedKuma makes a Kuma database with a group, three monitors in it (one in upside down mode), a tag,
// a channel that comes over and two that don't, a status page, and a monitor of a type Peekaping lacks
func seedKuma(t *testing.T, version string) string {
	t.Helper()
	type row = kumaimporttest.Row
	db := kumaimporttest.New(t, version)
	db.Insert("user", row{"username": "admin", "password": "x"})
	group := db.Insert("monitor", row{"name": "Backend", "type": "group", "user_id": 1, "interval": 60})
	http := func(name string, more row) int64 {
		values := row{"name": name, "type": "http", "url": "https://example.com/" + name, "user_id": 1, "interval": 60, "parent": group, "method": "GET", "accepted_statuscodes_json": `["200-299"]`}
		for column, value := range more {
			values[column] = value
		}
		return db.Insert("monitor", values)
	}
	api, worker := http("api", row{"weight": 1000}), http("worker", row{"active": 0, "weight": 2000})
	http("inverted", row{"weight": 500, "upside_down": 1})
	http("game server", row{"type": "steam"})
	tag := db.Insert("tag", row{"name": "production", "color": "#DC2626"})
	db.Insert("monitor_tag", row{"monitor_id": api, "tag_id": tag, "value": ""})
	for _, channel := range []row{
		{"name": "Ops webhook", "config": `{"type":"webhook","webhookURL":"https://example.com/hook","webhookContentType":"json"}`},
		{"name": "Old pager", "config": `{"type":"line","lineChannelAccessToken":"S3CRET","lineUserID":"U1"}`},
		{"name": "Unknown pager", "config": `{"type":"smseagle","smseagleToken":"S3CRET"}`},
	} {
		channel["user_id"], channel["active"] = 1, 1
		id := db.Insert("notification", channel)
		db.Insert("monitor_notification", row{"monitor_id": api, "notification_id": id})
	}
	page := db.Insert("status_page", row{"slug": "status", "title": "Status", "icon": "", "theme": "auto", "published": 1})
	db.Insert("incident", row{"title": "Slow checkout", "content": "We are on it", "style": "danger", "status_page_id": page, "created_date": "2026-03-01 10:00:00"})
	db.Insert("incident", row{"title": "Over", "content": "Fixed", "style": "info", "status_page_id": page, "active": 0, "pin": 0, "created_date": "2026-02-01 10:00:00"})
	draft := db.Insert("status_page", row{"slug": "draft", "title": "Draft", "icon": "", "theme": "auto", "published": 0})
	db.Insert("incident", row{"title": "Not published", "content": "Soon", "style": "info", "status_page_id": draft})
	section := db.Insert("group", row{"name": "Services", "status_page_id": page, "public": 1, "active": 1, "weight": 1})
	db.Insert("monitor_group", row{"monitor_id": worker, "group_id": section, "weight": 1})
	return fileContent(t, db.Path)
}

// uploadsLeft are the uploads that a request left behind in the temporary directory
func uploadsLeft(t *testing.T) []string {
	t.Helper()
	found, err := filepath.Glob(filepath.Join(os.TempDir(), "peekaping-kuma-*"))
	require.NoError(t, err)
	return found
}

// AC1 and AC2: a preview changes nothing, and the import makes what the preview said
func TestKumaImport_PreviewsAndThenImports(t *testing.T) {
	serial(t)
	t.Setenv("TMPDIR", t.TempDir())
	for _, version := range kumaimporttest.Versions {
		t.Run(version, func(t *testing.T) {
			a := newAppWithAdmin(t)
			target := a.emptyWorkspace(t, "Target", "target-owner@example.com")
			file := seedKuma(t, version)
			published := a.watchMonitors(t, "created", events.MonitorCreated)

			preview := a.kumaReport(t, file, true, target.owner)

			assert.True(t, preview.Preview)
			assert.Equal(t, 3, preview.Created.Monitors)
			assert.Equal(t, 1, preview.Created.MonitorGroups)
			require.NotNil(t, preview.Records)
			assert.Equal(t, []workspaceport.PlannedMonitor{
				{Name: "api", Type: "http", Active: true, GroupRef: preview.Records.MonitorGroups[0].Ref},
				{Name: "inverted", Type: "http", Active: true, GroupRef: preview.Records.MonitorGroups[0].Ref},
				{Name: "worker", Type: "http", Active: false, GroupRef: preview.Records.MonitorGroups[0].Ref},
			}, preview.Records.Monitors)
			assert.Equal(t, "Backend", preview.Records.MonitorGroups[0].Name)
			assert.Equal(t, []string{"production"}, preview.Records.Tags)
			assert.Equal(t, []workspaceport.PlannedPage{{Title: "Draft", Slug: "draft"}, {Title: "Status", Slug: "status"}}, preview.Records.StatusPages)
			assert.Equal(t, 3, preview.Created.Incidents)
			assert.Equal(t, []workspaceport.PlannedIncident{
				{Title: "Not published", Page: "Draft"},
				{Title: "Slow checkout", Page: "Status", Public: true},
				{Title: "Over", Page: "Status"},
			}, preview.Records.Incidents, "public are the open ones of a published page")
			before := a.exportDocument(t, target.owner)
			assert.Empty(t, before.Monitors, "a preview writes nothing")
			assert.Empty(t, before.Tags)
			assert.Empty(t, before.MonitorGroups)
			assert.Empty(t, before.NotificationChannels)

			report := a.kumaReport(t, file, false, target.owner)

			assert.False(t, report.Preview)
			assert.Nil(t, report.Records)
			assert.Equal(t, preview.Created, report.Created)
			assert.Equal(t, preview.Changes, report.Changes)
			after := a.exportDocument(t, target.owner)
			upsideDown := map[string]bool{}
			for _, monitor := range after.Monitors {
				upsideDown[monitor.Name] = monitor.UpsideDown
			}
			assert.Equal(t, map[string]bool{"api": false, "worker": false, "inverted": true}, upsideDown)
			require.Len(t, after.MonitorGroups, 1)
			assert.Equal(t, after.MonitorGroups[0].Ref, after.Monitors[0].GroupRef)
			require.Len(t, after.StatusPages, 2)
			page := after.StatusPages[1]
			require.Len(t, page.Sections, 1)
			assert.Equal(t, "Services", page.Sections[0].Name)
			posted := time.Date(2026, 3, 1, 10, 0, 0, 0, time.UTC)
			assert.Equal(t, []workspaceport.StatusPageIncident{
				{Title: "Slow checkout", Message: "We are on it", Severity: "critical", CreatedAt: posted, UpdatedAt: posted},
			}, page.Incidents[:1])
			require.Len(t, page.Incidents, 2)
			assert.Equal(t, "Over", page.Incidents[1].Title)
			assert.NotNil(t, page.Incidents[1].ResolvedAt)
			published.waitForMonitor(t, "api")
			assert.Empty(t, uploadsLeft(t), "the uploads are deleted")
		})
	}
}

// AC4: what doesn't come over is named, a skipped channel with the monitors that used it
func TestKumaImport_NamesWhatDoesNotComeOver(t *testing.T) {
	a := newAppWithAdmin(t)
	target := a.emptyWorkspace(t, "Target", "target-owner@example.com")

	res := a.importKuma(t, seedKuma(t, "2.5.3"), true, target.owner)

	assert.NotContains(t, res.Body.String(), "S3CRET", "the answer holds no secret")
	var report kumaimporthttp.Report
	require.NoError(t, json.Unmarshal(res.Body.Bytes(), &report), res.Body.String())
	skipped := map[string]workspaceport.Change{}
	for _, change := range report.Changes {
		skipped[change.Kind+" "+change.Name] = change
	}
	assert.Equal(t, []string{"api"}, skipped[kumaimport.NoteChannelSkippedProvider+" Unknown pager"].Monitors)
	assert.Equal(t, workspaceport.RecordMonitor, skipped[kumaimport.NoteMonitorSkippedType+" game server"].Record)
}

// AC7: a file that can't be imported is refused with its reason, and nothing is written
func TestKumaImport_RefusesOtherFiles(t *testing.T) {
	a := newAppWithAdmin(t)
	target := a.emptyWorkspace(t, "Target", "target-owner@example.com")
	db := kumaimporttest.New(t, "2.5.3")
	valid := fileContent(t, db.Path)
	db.Exec(`DROP TABLE knex_migrations`)
	old := fileContent(t, db.Path)
	for name, tc := range map[string]struct{ file, code, message string }{
		"empty":    {"", "NOT_KUMA_DATABASE", "not an Uptime Kuma database"},
		"text":     {"hello", "NOT_KUMA_DATABASE", "not an Uptime Kuma database"},
		"cut off":  {valid[:len(valid)/2], "KUMA_DATABASE_DAMAGED", "damaged"},
		"Kuma 1.x": {old, "KUMA_VERSION_NOT_SUPPORTED", "1.x"},
	} {
		for _, preview := range []bool{true, false} {
			res := a.importKuma(t, tc.file, preview, target.owner)
			require.Equal(t, http.StatusBadRequest, res.Code, "%s: %s", name, res.Body.String())
			var rejected workspaceport.ImportRejectedResponse
			require.NoError(t, json.Unmarshal(res.Body.Bytes(), &rejected))
			assert.Equal(t, tc.code, rejected.Error.Code, name)
			assert.Contains(t, rejected.Message, tc.message, name)
			assert.NotEmpty(t, rejected.Error.Problems, name)
		}
	}
	assert.Equal(t, http.StatusBadRequest, a.request(t, http.MethodPost, kumaImportPath+"?preview=maybe", valid, target.owner).Code)
	assert.Empty(t, a.exportDocument(t, target.owner).Monitors)
}

// AC10
func TestKumaImport_OnlyAnOwnerImports(t *testing.T) {
	a := newAppWithAdmin(t)
	w := a.seedExportable(t)
	file := seedKuma(t, "2.5.3")
	key := a.createKeyToken(t, w.owner)
	for _, preview := range []bool{true, false} {
		assert.Equal(t, http.StatusForbidden, a.importKuma(t, file, preview, w.admin).Code, "an admin")
		assert.Equal(t, http.StatusForbidden, a.importKuma(t, file, preview, w.member).Code, "a member")
		assert.Equal(t, http.StatusForbidden, a.importKuma(t, "not a database", preview, w.member).Code, "the role is checked before the file is read")
		assert.Equal(t, http.StatusUnauthorized, a.importKuma(t, file, preview, withHeader("X-API-Key", key)).Code, "an API key")
		assert.Equal(t, http.StatusUnauthorized, a.importKuma(t, file, preview).Code, "no sign-in")
	}
	assert.Len(t, a.exportDocument(t, w.owner).Monitors, 2, "nothing was imported")
}

// afterUpload runs once the whole body of a request was read
type afterUpload struct {
	io.Reader
	then func()
}

func (b *afterUpload) Read(p []byte) (int, error) {
	n, err := b.Reader.Read(p)
	if err == io.EOF && b.then != nil {
		b.then()
		b.then = nil
	}
	return n, err
}

// The upload can take half an hour. An owner who is removed or demoted meanwhile imports nothing.
func TestKumaImport_RefusesAnOwnerWhoLosesTheRoleMeanwhile(t *testing.T) {
	parallel(t)
	forEachDatabase(t, func(t *testing.T, a *app) {
		target := a.emptyWorkspace(t, "Target", "target-owner@example.com")
		file := seedKuma(t, "2.5.3")
		for name, revoke := range map[string]func(members workspace.MemberRepository, userID string) (bool, error){
			"demoted": func(members workspace.MemberRepository, userID string) (bool, error) {
				return members.UpdateRole(t.Context(), target.id, userID, workspace.RoleAdmin)
			},
			"removed": func(members workspace.MemberRepository, userID string) (bool, error) {
				return members.RemoveMember(t.Context(), target.id, userID)
			},
		} {
			leaver := a.userIn(t, name+"@example.com", target.id, workspace.RoleOwner)
			userID := a.userID(t, name+"@example.com")
			revoked := false
			res := a.importKuma(t, file, false, leaver, func(req *http.Request) {
				req.Body = io.NopCloser(&afterUpload{Reader: req.Body, then: func() {
					require.NoError(t, a.container.Invoke(func(members workspace.MemberRepository) (err error) {
						revoked, err = revoke(members, userID)
						return err
					}))
				}})
			})
			assert.True(t, revoked, name)
			assert.Equal(t, http.StatusForbidden, res.Code, "%s: %s", name, res.Body.String())
		}
		assert.Empty(t, a.exportDocument(t, target.owner).Monitors)
	})
}

func TestKumaImport_StaysInItsWorkspace(t *testing.T) {
	a := newAppWithAdmin(t)
	other := a.emptyWorkspace(t, "Other", "other-owner@example.com")
	target := a.emptyWorkspace(t, "Target", "target-owner@example.com")
	file := seedKuma(t, "2.5.3")
	a.kumaReport(t, file, false, other.owner)
	before := a.exportDocument(t, other.owner)

	report := a.kumaReport(t, file, false, target.owner)

	assert.Equal(t, 1, report.Created.Tags, "the tag of that name in the other workspace is not reused")
	assert.Equal(t, 2, report.Created.StatusPages)
	after := a.exportDocument(t, other.owner)
	after.ExportedAt = before.ExportedAt
	assert.Equal(t, before, after, "the other workspace is as it was")
	assert.Equal(t, http.StatusNotFound, a.importKuma(t, file, true, target.owner, inWorkspace(workspace.ID(other.id))).Code)
}

func TestKumaImport_TakesAFileUpToTheSetting(t *testing.T) {
	a := newAppWithAdmin(t, func(cfg *config.Config) { cfg.KumaImportMaxMB = 3 })
	target := a.emptyWorkspace(t, "Target", "target-owner@example.com")

	res := a.importKuma(t, strings.Repeat("a", 3*oneMiB), true, target.owner)
	assert.Equal(t, http.StatusBadRequest, res.Code, "3 MiB are received, and are no database")
	res = a.importKuma(t, strings.Repeat("a", 3*oneMiB+1), true, target.owner)
	assert.Equal(t, http.StatusRequestEntityTooLarge, res.Code, res.Body.String())
}

// AC3: a setting of the workspace that the import replaces is in the preview
func TestKumaImport_SaysWhichSettingsItReplaces(t *testing.T) {
	a := newAppWithAdmin(t)
	target := a.emptyWorkspace(t, "Target", "target-owner@example.com")
	db := kumaimporttest.New(t, "2.5.3")
	db.Insert("setting", kumaimporttest.Row{"key": "keepDataPeriodDays", "value": "90", "type": "general"})
	db.Insert("setting", kumaimporttest.Row{"key": "tlsExpiryNotifyDays", "value": "[3, 10]", "type": "general"})

	report := a.kumaReport(t, fileContent(t, db.Path), true, target.owner)

	assert.Contains(t, report.Changes, workspaceport.Change{Kind: "retention_replaced", Record: "settings", Name: "dataRetentionDays", From: "180", To: "90"})
	assert.Contains(t, report.Changes, workspaceport.Change{Kind: "cert_days_replaced", Record: "settings", Name: "certExpiryNotifyDays", From: "7, 14, 21", To: "3, 10"})
	assert.Equal(t, 180, a.exportDocument(t, target.owner).Settings.DataRetentionDays)
}

// The owner agreed to a preview, so an import that would now replace other settings is refused
func TestKumaImport_RefusesWhenTheSettingsChangedSinceThePreview(t *testing.T) {
	parallel(t)
	forEachDatabase(t, func(t *testing.T, a *app) {
		target := a.emptyWorkspace(t, "Target", "target-owner@example.com")
		db := kumaimporttest.New(t, "2.5.3")
		db.Insert("setting", kumaimporttest.Row{"key": "keepDataPeriodDays", "value": "180", "type": "general"})
		db.Insert("monitor", kumaimporttest.Row{"name": "API", "type": "http", "url": "https://example.com", "interval": 60})
		file := fileContent(t, db.Path)
		retention := func() int { return a.exportDocument(t, target.owner).Settings.DataRetentionDays }
		agreed := func(preview kumaimporthttp.Report) credentials {
			require.NotNil(t, preview.Replaces)
			return func(req *http.Request) { req.URL.RawQuery += "&replaces=" + url.QueryEscape(*preview.Replaces) }
		}
		preview := a.kumaReport(t, file, true, target.owner)
		assert.Empty(t, *preview.Replaces, "the file has the period the workspace has")
		require.NoError(t, a.container.Invoke(func(settings setting.WorkspaceService) error {
			_, err := settings.SetByKey(t.Context(), workspace.ID(target.id), workspace.DataRetentionPeriodKey, &shared.SettingModel{Value: "365", Type: "int"})
			return err
		}))

		res := a.importKuma(t, file, false, target.owner, agreed(preview))

		assert.Equal(t, http.StatusConflict, res.Code, res.Body.String())
		assert.Contains(t, res.Body.String(), "KUMA_SETTINGS_CHANGED")
		assert.Equal(t, 365, retention())
		assert.Empty(t, a.exportDocument(t, target.owner).Monitors)

		report := a.kumaReport(t, file, false, target.owner, agreed(a.kumaReport(t, file, true, target.owner)))

		assert.Nil(t, report.Replaces)
		assert.Contains(t, report.Changes, workspaceport.Change{Kind: "retention_replaced", Record: "settings", Name: "dataRetentionDays", From: "365", To: "180"})
		assert.Equal(t, 180, retention())
	})
}

// AC9: a setup of 60 monitors comes over at once, long names among them, and every active monitor
// is handed to the scheduler
func TestKumaImport_ALargerSetup(t *testing.T) {
	parallel(t)
	forEachDatabase(t, func(t *testing.T, a *app) {
		target := a.emptyWorkspace(t, "Target", "target-owner@example.com")
		db := kumaimporttest.New(t, "3.0.0-beta.1")
		long := strings.Repeat("long name ", 60)
		group := db.Insert("monitor", kumaimporttest.Row{"name": long, "type": "group"})
		page := db.Insert("status_page", kumaimporttest.Row{"slug": strings.Repeat("s", 300), "title": long, "icon": "", "theme": "auto"})
		section := db.Insert("group", kumaimporttest.Row{"name": long, "status_page_id": page, "public": 1, "active": 1})
		window := db.Insert("maintenance", kumaimporttest.Row{"title": long, "description": long, "strategy": "manual", "active": 0})
		channel := db.Insert("notification", kumaimporttest.Row{"name": long, "config": `{"type":"webhook","webhookURL":"https://example.com/hook"}`})
		tag := db.Insert("tag", kumaimporttest.Row{"name": long, "color": "#fff"})
		for i := range 60 {
			monitor := db.Insert("monitor", kumaimporttest.Row{"name": fmt.Sprintf("%02d %s", i, long), "type": "http", "url": "https://example.com", "interval": 60, "parent": group})
			db.Insert("monitor_group", kumaimporttest.Row{"monitor_id": monitor, "group_id": section})
			db.Insert("monitor_maintenance", kumaimporttest.Row{"monitor_id": monitor, "maintenance_id": window})
			db.Insert("monitor_notification", kumaimporttest.Row{"monitor_id": monitor, "notification_id": channel})
			db.Insert("monitor_tag", kumaimporttest.Row{"monitor_id": monitor, "tag_id": tag, "value": long})
		}
		published := a.watchMonitors(t, "created", events.MonitorCreated)

		report := a.kumaReport(t, fileContent(t, db.Path), false, target.owner)

		assert.Equal(t, workspaceport.Created{Tags: 1, NotificationChannels: 1, MonitorGroups: 1, Monitors: 60, Maintenances: 1, StatusPages: 1}, report.Created)
		require.Eventually(t, func() bool { return len(published.names()) == 60 }, 5*time.Second, 10*time.Millisecond)
		stored := a.exportDocument(t, target.owner)
		require.Len(t, stored.Monitors, 60)
		assert.Len(t, stored.StatusPages[0].Sections[0].MonitorRefs, 60)
		for _, m := range stored.Monitors {
			assert.True(t, m.Active)
			assert.Len(t, m.NotificationChannelRefs, 1)
			assert.Len(t, m.TagRefs, 1)
		}
	})
}
