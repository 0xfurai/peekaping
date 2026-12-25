package kumaimport

import (
	"time"
	"unicode/utf8"

	"peekaping/internal/modules/status_page"
	"peekaping/internal/modules/workspaceport"
)

// incidentSeverity is the severity of an incident by Kuma's style of it, which is a color. The other
// styles say nothing about how bad it is.
var incidentSeverity = map[string]string{"danger": "critical", "warning": "warning"}

// pageIncidents are the incidents of a page. Kuma's page shows an incident while it is both active
// and pinned. Any other is in the page's history, as a resolved one is here.
func (c *converter) pageIncidents(about about, rows []row) []workspaceport.StatusPageIncident {
	incidents := make([]workspaceport.StatusPageIncident, len(rows))
	for i, r := range rows {
		title := c.fitName(about.record, about.ref, r.text("title"), "Incident", 1, status_page.MaxIncidentTitleLength)
		created, updated := incidentTimes(r)
		incident := workspaceport.StatusPageIncident{
			Title: title, Message: incidentMessage(about, title, r.text("content")), Severity: "info", CreatedAt: created, UpdatedAt: updated,
		}
		if severity, ok := incidentSeverity[r.text("style")]; ok {
			incident.Severity = severity
		}
		if !r.flag("active") || !r.flag("pin") {
			// Resolving an incident is the last change Kuma makes to it
			incident.ResolvedAt = &updated
		}
		incidents[i] = incident
	}
	return incidents
}

// incidentMessage is the text of the incident, cut to what Peekaping takes
func incidentMessage(about about, title, content string) string {
	if utf8.RuneCountInString(content) <= status_page.MaxIncidentMessageLength {
		return content
	}
	about.changed("incident.content", title, "")
	return string([]rune(content)[:status_page.MaxIncidentMessageLength])
}

// incidentTimes are when the incident was posted and last changed. Kuma writes both in UTC, and leaves
// the second empty until the first change.
func incidentTimes(r row) (created, updated time.Time) {
	created, ok := incidentTime(r, "created_date")
	updated, changed := incidentTime(r, "last_updated_date")
	switch {
	case !ok && !changed:
		now := time.Now().UTC()
		return now, now
	case !ok:
		return updated, updated
	case !changed || updated.Before(created):
		return created, created
	}
	return created, updated
}

func incidentTime(r row, column string) (time.Time, bool) {
	return parseAs(r.text(column), time.DateTime, time.RFC3339)
}

// strayIncidents is how many incidents are of no page of the file, which Kuma shows nowhere
func (c *converter) strayIncidents() int {
	pages := map[string]bool{}
	for _, page := range c.data.rows("status_page") {
		pages[page.ref()] = true
	}
	stray := 0
	for _, incident := range c.data.rows("incident") {
		if !pages[incident.text("status_page_id")] {
			stray++
		}
	}
	return stray
}
