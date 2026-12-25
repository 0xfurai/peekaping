package kumaimport

import (
	"cmp"
	"math"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"peekaping/internal/modules/status_page"
	"peekaping/internal/modules/workspaceport"
)

const (
	// What the columns of Peekaping hold
	maxPageText, maxTheme = 255, 30
	// shortestPageName is the shortest slug and title of a page
	shortestPageName = 3
	// kumaIcon is the icon of a page that has none of its own: Kuma's logo
	kumaIcon = "/icon.svg"
	// kumaMinRefresh is the shortest time between refreshes of a page of Kuma, whatever it stores
	kumaMinRefresh = 5
)

// statusPages maps the pages with their domains, monitors and sections. A page links only to
// monitors that c.imported has.
func (c *converter) statusPages() []workspaceport.StatusPage {
	pages := []workspaceport.StatusPage{}
	domains := groupRows(c.data.rows("status_page_cname"), "status_page_id")
	sections := groupRows(c.data.rows("group"), "status_page_id")
	incidents := groupRows(c.data.rows("incident"), "status_page_id")
	links := groupRows(c.data.rows("monitor_group"), "group_id")
	for _, r := range c.data.rows("status_page") {
		ref := r.ref()
		page := workspaceport.StatusPage{
			Ref: ref, Description: r.text("description"), Published: r.flag("published"), FooterText: r.text("footer_text"),
		}
		page.Title = c.fitName(workspaceport.RecordStatusPage, ref, r.text("title"), "Page", shortestPageName, maxPageText)
		about := c.about(workspaceport.RecordStatusPage, ref, page.Title)
		page.Slug = pageSlug(about, r.text("slug"))
		page.Theme = pageTheme(about, r.text("theme"))
		page.Icon = pageIcon(about, r.text("icon"))
		page.AutoRefreshInterval = pageRefresh(about, r.integer("auto_refresh_interval"))
		notePageSettings(about, r)
		page.Domains = c.pageDomains(ref, domains[ref])
		page.Sections = c.pageSections(about, sections[ref], links)
		delete(sections, ref)
		page.Incidents = c.pageIncidents(about, incidents[ref])
		page.MonitorRefs = []string{}
		for _, section := range page.Sections {
			page.MonitorRefs = append(page.MonitorRefs, section.MonitorRefs...)
		}
		pages = append(pages, page)
	}
	return pages
}

// pageSlug is the slug, made long enough and no longer than its column
func pageSlug(about about, slug string) string {
	fitted := strings.TrimSpace(slug)
	if utf8.RuneCountInString(fitted) < shortestPageName {
		fitted = strings.TrimPrefix(fitted+"-page", "-")
	}
	if runes := []rune(fitted); len(runes) > maxPageText {
		fitted = string(runes[:maxPageText])
	}
	if fitted != slug {
		about.changed("slug", slug, fitted)
	}
	return fitted
}

// pageTheme keeps the theme. Peekaping's public page follows the visitor's choice and not the
// page's, so light and dark are noted.
func pageTheme(about about, theme string) string {
	if theme != "" && theme != "auto" {
		about.dropped("theme", theme)
	}
	if utf8.RuneCountInString(theme) > maxTheme {
		return ""
	}
	return theme
}

// pageIcon is the address of the page's icon. An uploaded one is a file beside Kuma's database.
func pageIcon(about about, icon string) string {
	switch {
	case icon == "" || icon == kumaIcon:
		return ""
	case utf8.RuneCountInString(icon) > maxPageText:
		about.dropped("icon", "")
		return ""
	case strings.HasPrefix(icon, "/"):
		about.dropped("icon", icon)
		return ""
	}
	return icon
}

func pageRefresh(about about, seconds int) int {
	if seconds < kumaMinRefresh {
		about.changed("auto_refresh_interval", strconv.Itoa(seconds), strconv.Itoa(kumaMinRefresh))
		return kumaMinRefresh
	}
	return min(seconds, math.MaxInt32)
}

// pageSetting is a column of status_page that Peekaping has no place for. used gives the value to
// note, and false when the page is as Kuma makes it.
type pageSetting struct {
	column string
	used   func(r row, column string) (string, bool)
}

// switchedOn is a flag that a new page has off
func switchedOn(r row, column string) (string, bool) { return "true", r.flag(column) }

// switchedOff is a flag that a new page has on
func switchedOff(r row, column string) (string, bool) { return "false", !r.flag(column) }

func filled(r row, column string) (string, bool) { return r.text(column), r.text(column) != "" }

// filledSecret is a text whose value no note may hold
func filledSecret(r row, column string) (string, bool) { return "", r.text(column) != "" }

// ownCSS is a stylesheet with something in it: Kuma's editor saves an empty "body {}" rule
func ownCSS(r row, column string) (string, bool) {
	css := strings.Join(strings.Fields(r.text(column)), "")
	return "", css != "" && css != "body{}"
}

// analyticsOn is analytics that Kuma puts on the page: it needs a type and an id
func analyticsOn(r row, column string) (string, bool) {
	return r.text(column), r.text(column) != "" && r.text("analytics_id") != ""
}

var pageSettings = []pageSetting{
	{"search_engine_index", switchedOff},
	{"show_tags", switchedOn},
	{"show_powered_by", switchedOff},
	{"show_certificate_expiry", switchedOn},
	{"show_only_last_heartbeat", switchedOn},
	{"custom_css", ownCSS},
	{"rss_title", filled},
	{"password", filledSecret},
	{"analytics_type", analyticsOn},
}

func notePageSettings(about about, r row) {
	for _, setting := range pageSettings {
		if value, used := setting.used(r, setting.column); used {
			about.dropped(setting.column, value)
		}
	}
}

func (c *converter) pageDomains(ref string, rows []row) []string {
	domains, seen := []string{}, map[string]bool{}
	for _, r := range rows {
		domain := strings.TrimSpace(r.text("domain"))
		switch {
		case domain == "" || seen[domain]:
		case utf8.RuneCountInString(domain) > maxPageText:
			c.about(workspaceport.RecordCustomDomain, ref, string([]rune(domain)[:maxPageText])).
				add(NoteSkippedInvalid, "it is longer than "+strconv.Itoa(maxPageText)+" characters", "", "")
		default:
			seen[domain] = true
			domains = append(domains, domain)
		}
	}
	return domains
}

// byWeight is the order Kuma reads the sections of a page and the monitors of a section in. The
// rows come in the order of their ids, which breaks a tie.
func byWeight(rows []row) []row {
	sorted := slices.Clone(rows)
	slices.SortStableFunc(sorted, func(a, b row) int { return cmp.Compare(a.integer("weight"), b.integer("weight")) })
	return sorted
}

// pageBuilder puts each monitor of a page in one section, once
type pageBuilder struct {
	c     *converter
	about about
	// listed are the monitors the page lists by themselves, which a group on the page leaves where
	// they are
	listed, placed map[string]bool
	// expanded are the groups on the page that have been expanded
	expanded map[string]bool
}

// pageSections are the public groups of the page as Kuma shows them
func (c *converter) pageSections(about about, groups []row, links map[string][]row) []workspaceport.StatusPageSection {
	b := &pageBuilder{c: c, about: about, listed: map[string]bool{}, placed: map[string]bool{}, expanded: map[string]bool{}}
	var shown []row
	for _, group := range byWeight(groups) {
		if !group.flag("public") {
			about.dropped("group.public", group.text("name"))
			continue
		}
		shown = append(shown, group)
		for _, link := range links[group.ref()] {
			b.listed[link.text("monitor_id")] = true
		}
	}
	sections := []workspaceport.StatusPageSection{}
	for _, group := range shown {
		name := c.fitName(about.record, about.ref, group.text("name"), "Section", 1, status_page.MaxSectionNameLength)
		section := workspaceport.StatusPageSection{Name: name, MonitorRefs: []string{}}
		for _, link := range byWeight(links[group.ref()]) {
			b.add(&section, link)
		}
		// each link is walked once, even in a file whose sections share an id
		delete(links, group.ref())
		sections = append(sections, section)
	}
	return sections
}

func (b *pageBuilder) add(section *workspaceport.StatusPageSection, link row) {
	monitor := link.text("monitor_id")
	if !b.c.imported[monitor] && !b.c.isGroup(monitor) {
		return
	}
	b.noteLink(monitor, link)
	if b.c.isGroup(monitor) {
		b.addGroup(section, monitor)
		return
	}
	if b.placed[monitor] {
		b.about.dropped("monitor_group", b.c.names[monitor]+" in "+section.Name)
		return
	}
	b.place(section, monitor)
}

// addGroup shows the monitors below a group of Kuma, which a page of Peekaping can't show itself
func (b *pageBuilder) addGroup(section *workspaceport.StatusPageSection, group string) {
	if b.expanded[group] {
		return
	}
	b.expanded[group] = true
	b.about.changed("monitor_group", b.c.names[group], "the monitors in it")
	for _, monitor := range b.c.monitorsOf(group) {
		if !b.listed[monitor] && !b.placed[monitor] {
			b.place(section, monitor)
		}
	}
}

func (b *pageBuilder) place(section *workspaceport.StatusPageSection, monitor string) {
	b.placed[monitor] = true
	section.MonitorRefs = append(section.MonitorRefs, monitor)
}

// noteLink notes the link to what the monitor checks that Kuma shows beside it: the custom URL, or
// else the monitor's own. Either can hold credentials.
func (b *pageBuilder) noteLink(monitor string, link row) {
	if !link.flag("send_url") {
		return
	}
	setting, url := "custom_url", link.text("custom_url")
	if url == "" {
		setting, url = "send_url", b.c.monitorRows[monitor].text("url")
	}
	if url != "" && url != "https://" {
		b.about.dropped(setting, b.c.names[monitor])
	}
}
