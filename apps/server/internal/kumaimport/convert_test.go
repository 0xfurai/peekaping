package kumaimport

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"peekaping/internal/kumaimport/kumaimporttest"
	"peekaping/internal/modules/healthcheck/executor"
	"peekaping/internal/modules/maintenance"
	"peekaping/internal/modules/monitor"
	"peekaping/internal/modules/notification_channel"
	"peekaping/internal/modules/workspaceport"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
)

// serverCheck is the check of a real server, with every monitor type and provider it has
func serverCheck() Check {
	logger := zap.NewNop().Sugar()
	return workspaceport.NewService(workspaceport.Dependencies{
		Providers:          notification_channel.NewProviderRegistry(logger, nil, nil, nil, nil),
		MonitorService:     monitor.NewMonitorService(nil, nil, nil, nil, nil, nil, executor.NewExecutorRegistry(logger), nil, nil, logger),
		MaintenanceService: maintenance.NewService(nil, nil, logger),
	}).Check
}

// convert converts the database with the check of a real server, and holds the document to it:
// what the converter gives must be importable as it is
func convert(t *testing.T, db *kumaimporttest.DB) *Result {
	t.Helper()
	result, err := Convert(t.Context(), db.Path, serverCheck())
	require.NoError(t, err)
	require.Empty(t, serverCheck()(result.Document), "the document must have nothing wrong with it")
	return result
}

// eachVersion runs the test on a new database of each version of Kuma
func eachVersion(t *testing.T, test func(t *testing.T, db *kumaimporttest.DB)) {
	for _, version := range kumaimporttest.Versions {
		t.Run(version, func(t *testing.T) { test(t, kumaimporttest.New(t, version)) })
	}
}

// notesOf are the notes of the kind
func notesOf(result *Result, kind string) []workspaceport.Change {
	found := []workspaceport.Change{}
	for _, note := range result.Notes {
		if note.Kind == kind {
			found = append(found, note)
		}
	}
	return found
}

func httpMonitor(name string, more kumaimporttest.Row) kumaimporttest.Row {
	r := kumaimporttest.Row{"name": name, "type": "http", "url": "https://example.com", "interval": 60, "retry_interval": 60, "timeout": 48}
	for column, value := range more {
		r[column] = value
	}
	return r
}

// AC5: the groups and the order of the monitors in them are Kuma's
func TestConvert_KeepsGroupsAndOrder(t *testing.T) {
	eachVersion(t, func(t *testing.T, db *kumaimporttest.DB) {
		prod := db.Insert("monitor", kumaimporttest.Row{"name": "Production", "type": "group"})
		eu := db.Insert("monitor", kumaimporttest.Row{"name": "EU", "type": "group", "parent": prod})
		first := db.Insert("monitor", kumaimporttest.Row{"name": "Urgent", "type": "group", "weight": 3000})
		db.Insert("monitor", httpMonitor("beta", kumaimporttest.Row{"parent": eu}))
		db.Insert("monitor", httpMonitor("Alpha", kumaimporttest.Row{"parent": eu}))
		db.Insert("monitor", httpMonitor("heavy", kumaimporttest.Row{"parent": eu, "weight": 2500}))
		db.Insert("monitor", httpMonitor("a paused one", kumaimporttest.Row{"parent": eu, "weight": 9000, "active": 0}))
		db.Insert("monitor", httpMonitor("top", nil))

		doc := convert(t, db).Document

		assert.Equal(t, []workspaceport.MonitorGroup{
			{Ref: ref(eu), Name: "EU", ParentRef: ref(prod), Position: 1},
			{Ref: ref(prod), Name: "Production", Position: 2},
			{Ref: ref(first), Name: "Urgent", Position: 1},
		}, doc.MonitorGroups)
		places := map[string][2]any{}
		for _, m := range doc.Monitors {
			places[m.Name] = [2]any{m.GroupRef, m.Position}
		}
		assert.Equal(t, map[string][2]any{
			"heavy": {ref(eu), 1}, "Alpha": {ref(eu), 2}, "beta": {ref(eu), 3}, "a paused one": {ref(eu), 4}, "top": {"", 1},
		}, places)
	})
}

// A paused group of Kuma pauses all below it, and a group of Peekaping can't
func TestConvert_PausesWhatAPausedGroupPaused(t *testing.T) {
	db := kumaimporttest.New(t, "2.5.3")
	outer := db.Insert("monitor", kumaimporttest.Row{"name": "Outer", "type": "group", "active": 0})
	inner := db.Insert("monitor", kumaimporttest.Row{"name": "Inner", "type": "group", "parent": outer})
	db.Insert("monitor", httpMonitor("inside", kumaimporttest.Row{"parent": inner}))
	db.Insert("monitor", httpMonitor("paused itself", kumaimporttest.Row{"parent": inner, "active": 0}))
	db.Insert("monitor", httpMonitor("outside", nil))

	result := convert(t, db)

	active := map[string]bool{}
	for _, m := range result.Document.Monitors {
		active[m.Name] = m.Active
	}
	assert.Equal(t, map[string]bool{"inside": false, "paused itself": false, "outside": true}, active)
	notes := notesOf(result, NotePausedByGroup)
	require.Len(t, notes, 1)
	assert.Equal(t, "inside", notes[0].Name)
	assert.Equal(t, "Outer", notes[0].Reason)
}

func TestConvert_TagsTakeTheirValues(t *testing.T) {
	db := kumaimporttest.New(t, "2.5.3")
	web, api := db.Insert("monitor", httpMonitor("web", nil)), db.Insert("monitor", httpMonitor("api", nil))
	env := db.Insert("tag", kumaimporttest.Row{"name": "env", "color": "#059669"})
	again := db.Insert("tag", kumaimporttest.Row{"name": "env", "color": "#DC2626"})
	db.Insert("tag", kumaimporttest.Row{"name": "unused", "color": "red"})
	db.Insert("monitor_tag", kumaimporttest.Row{"monitor_id": web, "tag_id": env, "value": "prod"})
	db.Insert("monitor_tag", kumaimporttest.Row{"monitor_id": web, "tag_id": env, "value": ""})
	db.Insert("monitor_tag", kumaimporttest.Row{"monitor_id": api, "tag_id": again, "value": "prod"})

	result := convert(t, db)

	names := map[string]string{}
	colors := map[string]string{}
	for _, tag := range result.Document.Tags {
		names[tag.Ref], colors[tag.Name] = tag.Name, tag.Color
	}
	assert.Equal(t, map[string]string{"env": "#059669", "env: prod": "#059669", "unused": fallbackTagColor}, colors)
	linked := map[string][]string{}
	for _, m := range result.Document.Monitors {
		for _, tag := range m.TagRefs {
			linked[m.Name] = append(linked[m.Name], names[tag])
		}
	}
	assert.Equal(t, map[string][]string{"web": {"env: prod", "env"}, "api": {"env: prod"}}, linked)
}

// AC7: a file that can't be a Kuma database is refused, and says which way
func TestConvert_RefusesOtherFiles(t *testing.T) {
	file := func(t *testing.T, content []byte) string {
		path := filepath.Join(t.TempDir(), "upload")
		require.NoError(t, os.WriteFile(path, content, 0o600))
		return path
	}
	damagedCopy := func(t *testing.T) string {
		db := kumaimporttest.New(t, "2.5.3")
		for range 200 {
			db.Insert("monitor", httpMonitor("some monitor", nil))
		}
		content, err := os.ReadFile(db.Path)
		require.NoError(t, err)
		for i := len(content) / 2; i < len(content); i++ {
			content[i] = 0xA5
		}
		return file(t, content)
	}
	cases := map[string]struct {
		path func(t *testing.T) string
		want error
	}{
		"text":  {func(t *testing.T) string { return file(t, []byte(`{"format": "peekaping-workspace"}`)) }, ErrNotKuma},
		"empty": {func(t *testing.T) string { return file(t, nil) }, ErrNotKuma},
		"another program's database": {func(t *testing.T) string {
			db := kumaimporttest.New(t, "2.5.3")
			db.Exec(`DROP TABLE heartbeat`)
			return db.Path
		}, ErrNotKuma},
		"views in the place of tables": {func(t *testing.T) string {
			db := kumaimporttest.New(t, "2.5.3")
			db.Exec(`DROP TABLE status_page; CREATE VIEW status_page AS SELECT 1 AS id`)
			return db.Path
		}, ErrNotKuma},
		"Kuma 1.x": {func(t *testing.T) string {
			db := kumaimporttest.New(t, "2.5.3")
			db.Exec(`DROP TABLE knex_migrations`)
			return db.Path
		}, ErrOldVersion},
		"half overwritten": {damagedCopy, ErrDamaged},
		"only a header":    {func(t *testing.T) string { return file(t, []byte(sqliteHeader+"nothing else")) }, ErrDamaged},
		"a cut off copy": {func(t *testing.T) string {
			content, err := os.ReadFile(kumaimporttest.New(t, "2.5.3").Path)
			require.NoError(t, err)
			return file(t, content[:len(content)/3])
		}, ErrDamaged},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			_, err := Convert(t.Context(), tc.path(t), serverCheck())
			assert.ErrorIs(t, err, tc.want)
		})
	}
}

// A file made to keep the server busy: ids that Kuma's schema would refuse, and groups nested as deep
// as there are rows
func TestConvert_EndsOnACraftedFile(t *testing.T) {
	crafted := func(t *testing.T, rows string) string {
		db := kumaimporttest.New(t, "2.5.3")
		db.Exec(`DROP TABLE monitor; CREATE TABLE monitor (id, name, type, parent, active, weight); ` + rows)
		return db.Path
	}
	for name, rows := range map[string]string{
		"a group without an id":    `INSERT INTO monitor VALUES (NULL, 'loop', 'group', NULL, 1, 1)`,
		"a group with an empty id": `INSERT INTO monitor VALUES ('', 'loop', 'group', NULL, 1, 1)`,
		"an id used twice": `WITH RECURSIVE n(i) AS (SELECT 1 UNION ALL SELECT i + 1 FROM n WHERE i < 60)
			INSERT INTO monitor SELECT i, 'g', 'group', i - 1, 1, 1 FROM n UNION ALL SELECT i, 'g', 'group', i - 1, 1, 1 FROM n`,
	} {
		t.Run(name, func(t *testing.T) {
			_, err := Convert(t.Context(), crafted(t, rows), serverCheck())
			assert.ErrorIs(t, err, ErrDamaged)
		})
	}
	t.Run("too many rows", func(t *testing.T) {
		_, err := Convert(t.Context(), crafted(t, `WITH RECURSIVE n(i) AS (SELECT 1 UNION ALL SELECT i + 1 FROM n WHERE i <= 20000)
			INSERT INTO monitor SELECT i, 'm', 'push', NULL, 1, 1 FROM n`), serverCheck())
		assert.ErrorIs(t, err, ErrTooLarge)
	})
	t.Run("deep groups", func(t *testing.T) {
		_, err := Convert(t.Context(), crafted(t, `WITH RECURSIVE n(i) AS (SELECT 1 UNION ALL SELECT i + 1 FROM n WHERE i < 3000)
			INSERT INTO monitor SELECT i, 'g', 'group', i - 1, 1, 1 FROM n UNION ALL SELECT i + 3000, 'm', 'push', 3000, 1, 1 FROM n`), serverCheck())
		require.NoError(t, err)
	})
}

// A name longer than the column of PostgreSQL would fail the whole import
func TestConvert_CutsNamesToWhatTheDatabaseHolds(t *testing.T) {
	db := kumaimporttest.New(t, "2.5.3")
	long := strings.Repeat("я", 400)
	db.Insert("monitor", httpMonitor(long, nil))
	db.Insert("notification", kumaimporttest.Row{"name": long, "config": `{"type":"webhook","webhookURL":"https://example.com"}`, "user_id": 1})
	db.Insert("proxy", kumaimporttest.Row{"user_id": 1, "protocol": "http", "host": long, "port": 80, "auth": 0, "active": 1})

	result := convert(t, db)

	assert.Equal(t, long[:150*len("я")], result.Document.Monitors[0].Name)
	assert.Equal(t, long[:255*len("я")], result.Document.NotificationChannels[0].Name)
	assert.Empty(t, result.Document.Proxies)
	assert.Len(t, notesOf(result, NoteNameChanged), 2)
	assert.Len(t, notesOf(result, NoteSkippedInvalid), 1)
}

func TestConvert_NamesWhatAGroupLoses(t *testing.T) {
	db := kumaimporttest.New(t, "2.5.3")
	db.Insert("monitor", kumaimporttest.Row{"name": "Backend", "type": "group", "description": "the backend", "upside_down": 1})
	db.Insert("monitor", kumaimporttest.Row{"name": "Plain", "type": "group"})
	var lost []string
	for _, note := range notesOf(convert(t, db), NoteSettingDropped) {
		lost = append(lost, note.Name+" "+note.Reason)
	}
	assert.Equal(t, []string{"Backend description", "Backend upside_down"}, lost)
}

// A channel Peekaping refuses names every monitor that used it, one that stays behind itself too
func TestConvert_NamesAllMonitorsOfAnInvalidChannel(t *testing.T) {
	db := kumaimporttest.New(t, "2.5.3")
	channel := db.Insert("notification", kumaimporttest.Row{"name": "Hook", "config": `{"type":"webhook","webhookURL":"not a url"}`, "user_id": 1})
	for _, monitor := range []kumaimporttest.Row{httpMonitor("kept", nil), httpMonitor("inverted", kumaimporttest.Row{"upside_down": 1})} {
		db.Insert("monitor_notification", kumaimporttest.Row{"monitor_id": db.Insert("monitor", monitor), "notification_id": channel})
	}
	notes := notesOf(convert(t, db), NoteSkippedInvalid)
	require.Len(t, notes, 1)
	assert.Equal(t, []string{"inverted", "kept"}, notes[0].Monitors)
}

// A database whose rows, or one value, are more than a setup ever is must not fill the memory
func TestConvert_RefusesAHugeSetup(t *testing.T) {
	t.Run("one value", func(t *testing.T) {
		db := kumaimporttest.New(t, "2.5.3")
		db.Exec(`INSERT INTO tag (name, color) VALUES (zeroblob(17 * 1024 * 1024), '#fff')`)
		_, err := Convert(t.Context(), db.Path, serverCheck())
		assert.ErrorIs(t, err, ErrTooLarge)
	})
	t.Run("many rows", func(t *testing.T) {
		db := kumaimporttest.New(t, "2.5.3")
		db.Exec(`WITH RECURSIVE n(i) AS (SELECT 1 UNION ALL SELECT i + 1 FROM n WHERE i < 9)
			INSERT INTO tag (name, color) SELECT zeroblob(8 * 1024 * 1024), '#fff' FROM n`)
		_, err := Convert(t.Context(), db.Path, serverCheck())
		assert.ErrorIs(t, err, ErrTooLarge)
	})
}

// The groups of a hand-made file can be inside each other, which must not hang the import
func TestConvert_BreaksALoopOfGroups(t *testing.T) {
	db := kumaimporttest.New(t, "2.5.3")
	a := db.Insert("monitor", kumaimporttest.Row{"name": "A", "type": "group"})
	b := db.Insert("monitor", kumaimporttest.Row{"name": "B", "type": "group", "parent": a})
	db.Exec(`UPDATE monitor SET parent = ? WHERE id = ?`, b, a)

	assert.Len(t, convert(t, db).Document.MonitorGroups, 2)
}

// Kuma's form turns the warning on for every monitor, so one note says it for all of them
func TestConvert_NotesDomainExpiryOnce(t *testing.T) {
	db := kumaimporttest.New(t, "2.5.3")
	for _, name := range []string{"one", "two"} {
		db.Insert("monitor", httpMonitor(name, kumaimporttest.Row{"domain_expiry_notification": 1}))
	}
	db.Insert("monitor", httpMonitor("without", kumaimporttest.Row{"domain_expiry_notification": 0}))

	assert.Equal(t, []workspaceport.Change{
		{Kind: NoteSettingDropped, Record: workspaceport.RecordSettings, Reason: "domain_expiry_notification", From: "2"},
	}, convert(t, db).Notes)
}
