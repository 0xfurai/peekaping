package kumaimport

import (
	"strings"
	"testing"

	"peekaping/internal/kumaimport/kumaimporttest"
	"peekaping/internal/modules/workspaceport"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// pageRow is a status page as Kuma adds one (saveStatusPage and addStatusPage)
func pageRow(title string, more kumaimporttest.Row) kumaimporttest.Row {
	r := kumaimporttest.Row{"slug": strings.ToLower(title), "title": title, "icon": "", "theme": "auto"}
	for column, value := range more {
		r[column] = value
	}
	return r
}

func sectionRow(page int64, name string, weight int) kumaimporttest.Row {
	return kumaimporttest.Row{"status_page_id": page, "name": name, "weight": weight, "public": 1}
}

func onSection(db *kumaimporttest.DB, section, monitor int64, weight int, more kumaimporttest.Row) {
	r := kumaimporttest.Row{"group_id": section, "monitor_id": monitor, "weight": weight}
	for column, value := range more {
		r[column] = value
	}
	db.Insert("monitor_group", r)
}

// A page as Kuma saves it, with everything at Kuma's defaults: all of it comes over and nothing
// is noted
func TestConvert_StatusPage(t *testing.T) {
	eachVersion(t, func(t *testing.T, db *kumaimporttest.DB) {
		web := db.Insert("monitor", httpMonitor("web", nil))
		api := db.Insert("monitor", httpMonitor("api", nil))
		mail := db.Insert("monitor", httpMonitor("mail", nil))
		page := db.Insert("status_page", pageRow("Public", kumaimporttest.Row{
			"description": "All we run", "footer_text": "Since 2020", "theme": "auto", "icon": "/icon.svg",
			// what StatusPage.vue puts in an empty stylesheet, and then saves
			"custom_css": "body {\n  \n}\n",
		}))
		last := db.Insert("group", sectionRow(page, "Internal", 2))
		first := db.Insert("group", sectionRow(page, "Services", 1))
		tie := db.Insert("group", sectionRow(page, "Extras", 2))
		onSection(db, first, api, 2, nil)
		onSection(db, first, web, 1, nil)
		onSection(db, last, mail, 1, nil)
		db.Insert("status_page_cname", kumaimporttest.Row{"status_page_id": page, "domain": "status.example.com"})
		require.NotZero(t, tie)

		result := convert(t, db)

		assert.Equal(t, []workspaceport.StatusPage{{
			Ref: ref(page), Slug: "public", Title: "Public", Description: "All we run", Theme: "auto", Published: true,
			FooterText: "Since 2020", AutoRefreshInterval: 300, Domains: []string{"status.example.com"},
			MonitorRefs: []string{ref(web), ref(api), ref(mail)},
			Incidents:   []workspaceport.StatusPageIncident{},
			Sections: []workspaceport.StatusPageSection{
				{Name: "Services", MonitorRefs: []string{ref(web), ref(api)}},
				{Name: "Internal", MonitorRefs: []string{ref(mail)}},
				{Name: "Extras", MonitorRefs: []string{}},
			},
		}}, result.Document.StatusPages)
		assert.Empty(t, notesAbout(result, workspaceport.RecordStatusPage))
	})
}

// Each setting of a page that Peekaping doesn't have, or holds differently
func TestConvert_StatusPageSettings(t *testing.T) {
	dropped := func(setting, value string) []workspaceport.Change {
		return []workspaceport.Change{{Kind: NoteSettingDropped, Name: "Public", Reason: setting, From: value}}
	}
	changed := func(field, from, to string) []workspaceport.Change {
		return []workspaceport.Change{{Kind: NoteValueChanged, Name: "Public", Reason: field, From: from, To: to}}
	}
	none := func(*workspaceport.StatusPage) {}
	longData := "data:image/png;base64," + strings.Repeat("A", 300)
	cases := map[string]struct {
		row   kumaimporttest.Row
		want  func(p *workspaceport.StatusPage)
		notes []workspaceport.Change
	}{
		"not published":         {kumaimporttest.Row{"published": 0}, func(p *workspaceport.StatusPage) { p.Published = false }, nil},
		"hidden from search":    {kumaimporttest.Row{"search_engine_index": 0}, none, dropped("search_engine_index", "false")},
		"tags shown":            {kumaimporttest.Row{"show_tags": 1}, none, dropped("show_tags", "true")},
		"no powered by":         {kumaimporttest.Row{"show_powered_by": 0}, none, dropped("show_powered_by", "false")},
		"certificate expiry":    {kumaimporttest.Row{"show_certificate_expiry": 1}, none, dropped("show_certificate_expiry", "true")},
		"only the last beat":    {kumaimporttest.Row{"show_only_last_heartbeat": 1}, none, dropped("show_only_last_heartbeat", "true")},
		"a stylesheet":          {kumaimporttest.Row{"custom_css": "body { color: red }"}, none, dropped("custom_css", "")},
		"an RSS title":          {kumaimporttest.Row{"rss_title": "News"}, none, dropped("rss_title", "News")},
		"a password":            {kumaimporttest.Row{"password": "hunter2pass"}, none, dropped("password", "")},
		"analytics":             {kumaimporttest.Row{"analytics_type": "google", "analytics_id": "G-1"}, none, dropped("analytics_type", "google")},
		"analytics of a server": {kumaimporttest.Row{"analytics_type": "umami", "analytics_id": "1", "analytics_script_url": "https://u:hunter2pass@a.example.com/s.js"}, none, dropped("analytics_type", "umami")},
		"analytics not set up":  {kumaimporttest.Row{"analytics_id": "G-1"}, none, nil},
		"a dark theme":          {kumaimporttest.Row{"theme": "dark"}, func(p *workspaceport.StatusPage) { p.Theme = "dark" }, dropped("theme", "dark")},
		"a theme too long":      {kumaimporttest.Row{"theme": strings.Repeat("x", 31)}, func(p *workspaceport.StatusPage) { p.Theme = "" }, dropped("theme", strings.Repeat("x", 31))},
		"an icon on the web":    {kumaimporttest.Row{"icon": "https://example.com/logo.png"}, func(p *workspaceport.StatusPage) { p.Icon = "https://example.com/logo.png" }, nil},
		"an uploaded icon":      {kumaimporttest.Row{"icon": "/upload/logo1.png?t=17"}, none, dropped("icon", "/upload/logo1.png?t=17")},
		"an icon in the text":   {kumaimporttest.Row{"icon": longData}, none, dropped("icon", "")},
		"a refresh under 5s":    {kumaimporttest.Row{"auto_refresh_interval": 0}, func(p *workspaceport.StatusPage) { p.AutoRefreshInterval = 5 }, changed("auto_refresh_interval", "0", "5")},
		"a refresh of a minute": {kumaimporttest.Row{"auto_refresh_interval": 60}, func(p *workspaceport.StatusPage) { p.AutoRefreshInterval = 60 }, nil},
		"a short slug":          {kumaimporttest.Row{"slug": "eu"}, func(p *workspaceport.StatusPage) { p.Slug = "eu-page" }, changed("slug", "eu", "eu-page")},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			db := kumaimporttest.New(t, "2.5.3")
			page := db.Insert("status_page", pageRow("Public", tc.row))

			result := convert(t, db)

			want := workspaceport.StatusPage{
				Ref: ref(page), Slug: "public", Title: "Public", Published: true, AutoRefreshInterval: 300,
				Theme: "auto", Domains: []string{}, MonitorRefs: []string{}, Sections: []workspaceport.StatusPageSection{},
				Incidents: []workspaceport.StatusPageIncident{},
			}
			tc.want(&want)
			assert.Equal(t, []workspaceport.StatusPage{want}, result.Document.StatusPages)
			notes := []workspaceport.Change{}
			for _, note := range tc.notes {
				note.Record, note.Ref = workspaceport.RecordStatusPage, ref(page)
				notes = append(notes, note)
			}
			assert.Equal(t, notes, notesAbout(result, workspaceport.RecordStatusPage))
			assertNoSecrets(t, result, "hunter2pass")
		})
	}
}

func TestConvert_StatusPageNamesAndDomains(t *testing.T) {
	db := kumaimporttest.New(t, "2.5.3")
	page := db.Insert("status_page", pageRow("EU", kumaimporttest.Row{"slug": "europe"}))
	db.Insert("group", sectionRow(page, " ", 1))
	db.Insert("group", sectionRow(page, strings.Repeat("é", 151), 2))
	for _, domain := range []string{" a.example.com ", "", strings.Repeat("a", 256)} {
		db.Insert("status_page_cname", kumaimporttest.Row{"status_page_id": page, "domain": domain})
	}

	result := convert(t, db)

	require.Len(t, result.Document.StatusPages, 1)
	got := result.Document.StatusPages[0]
	assert.Equal(t, "EU Page", got.Title)
	assert.Equal(t, []string{"a.example.com"}, got.Domains)
	assert.Equal(t, []workspaceport.StatusPageSection{
		{Name: "Section", MonitorRefs: []string{}},
		{Name: strings.Repeat("é", 150), MonitorRefs: []string{}},
	}, got.Sections)
	assert.Len(t, notesOf(result, NoteNameChanged), 3)
	skipped := notesOf(result, NoteSkippedInvalid)
	require.Len(t, skipped, 1)
	assert.Equal(t, workspaceport.RecordCustomDomain, skipped[0].Record)
	assert.Equal(t, "it is longer than 255 characters", skipped[0].Reason)
}

// A monitor is in one section once, a group of Kuma is the monitors below it, and a section that
// isn't public doesn't show
func TestConvert_StatusPageMonitors(t *testing.T) {
	eachVersion(t, func(t *testing.T, db *kumaimporttest.DB) {
		group := db.Insert("monitor", kumaimporttest.Row{"name": "Production", "type": "group"})
		web := db.Insert("monitor", httpMonitor("web", kumaimporttest.Row{"parent": group}))
		db1 := db.Insert("monitor", httpMonitor("db", kumaimporttest.Row{"parent": group, "weight": 1}))
		api := db.Insert("monitor", httpMonitor("api", nil))
		hidden := db.Insert("monitor", httpMonitor("hidden", nil))
		other := db.Insert("monitor", kumaimporttest.Row{"name": "other", "type": "nothing-like-it"})
		page := db.Insert("status_page", pageRow("Public", nil))
		first := db.Insert("group", sectionRow(page, "First", 1))
		second := db.Insert("group", sectionRow(page, "Second", 2))
		private := db.Insert("group", kumaimporttest.Row{"status_page_id": page, "name": "Private", "weight": 3, "public": 0})
		onSection(db, first, group, 1, nil)
		onSection(db, first, api, 2, nil)
		onSection(db, first, other, 3, nil)
		onSection(db, second, web, 1, nil)
		onSection(db, second, api, 2, nil)
		onSection(db, private, hidden, 1, nil)

		result := convert(t, db)

		require.Len(t, result.Document.StatusPages, 1)
		got := result.Document.StatusPages[0]
		// web stays where the page lists it, so the group brings only db
		assert.Equal(t, []workspaceport.StatusPageSection{
			{Name: "First", MonitorRefs: []string{ref(db1), ref(api)}},
			{Name: "Second", MonitorRefs: []string{ref(web)}},
		}, got.Sections)
		assert.Equal(t, []string{ref(db1), ref(api), ref(web)}, got.MonitorRefs)
		note := func(kind, reason, from, to string) workspaceport.Change {
			return workspaceport.Change{Kind: kind, Record: workspaceport.RecordStatusPage, Ref: ref(page), Name: "Public", Reason: reason, From: from, To: to}
		}
		assert.Equal(t, []workspaceport.Change{
			note(NoteSettingDropped, "group.public", "Private", ""),
			note(NoteValueChanged, "monitor_group", "Production", "the monitors in it"),
			note(NoteSettingDropped, "monitor_group", "api in Second", ""),
		}, notesAbout(result, workspaceport.RecordStatusPage))
	})
}

// Kuma can put a link to what a monitor checks beside it
func TestConvert_StatusPageLinks(t *testing.T) {
	db := kumaimporttest.New(t, "2.5.3")
	page := db.Insert("status_page", pageRow("Public", nil))
	section := db.Insert("group", sectionRow(page, "Services", 1))
	links := []struct {
		name string
		url  any
		more kumaimporttest.Row
	}{
		{"its own", "https://u:hunter2pass@example.com", kumaimporttest.Row{"send_url": 1}},
		{"another", "https://example.com", kumaimporttest.Row{"send_url": 1, "custom_url": "https://example.com/?token=hunter2pass"}},
		// Kuma shows no link for a monitor with no address
		{"no address", "https://", kumaimporttest.Row{"send_url": 1}},
		{"not sent", "https://example.com", kumaimporttest.Row{"custom_url": "https://example.org"}},
	}
	for i, link := range links {
		monitor := db.Insert("monitor", httpMonitor(link.name, kumaimporttest.Row{"url": link.url}))
		onSection(db, section, monitor, i, link.more)
	}

	result := convert(t, db)

	note := func(reason, from string) workspaceport.Change {
		return workspaceport.Change{Kind: NoteSettingDropped, Record: workspaceport.RecordStatusPage, Ref: ref(page), Name: "Public", Reason: reason, From: from}
	}
	assert.Equal(t, []workspaceport.Change{note("send_url", "its own"), note("custom_url", "another")},
		notesAbout(result, workspaceport.RecordStatusPage))
	assertNoSecrets(t, result, "hunter2pass")
}
