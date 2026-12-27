package kumaimport

import (
	"strings"
	"testing"
	"time"

	"peekaping/internal/kumaimport/kumaimporttest"
	"peekaping/internal/modules/workspaceport"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// incidentRow is an incident as Kuma posts one (postIncident)
func incidentRow(page int64, title, style string, more kumaimporttest.Row) kumaimporttest.Row {
	r := kumaimporttest.Row{
		"status_page_id": page, "title": title, "content": "About " + title, "style": style, "pin": 1, "active": 1,
		"created_date": "2026-03-01 10:00:00",
	}
	for column, value := range more {
		r[column] = value
	}
	return r
}

// The incidents of a page come over with their times. Those Kuma doesn't show are resolved.
func TestConvert_Incidents(t *testing.T) {
	posted := time.Date(2026, 3, 1, 10, 0, 0, 0, time.UTC)
	changed := time.Date(2026, 3, 2, 11, 30, 0, 0, time.UTC)
	resolved := kumaimporttest.Row{"pin": 0, "active": 0, "last_updated_date": "2026-03-02 11:30:00"}
	eachVersion(t, func(t *testing.T, db *kumaimporttest.DB) {
		page := db.Insert("status_page", pageRow("Public", nil))
		other := db.Insert("status_page", pageRow("Quiet", nil))
		db.Insert("incident", incidentRow(page, "new", "danger", nil))
		db.Insert("incident", incidentRow(page, "edited", "warning", kumaimporttest.Row{"last_updated_date": "2026-03-02 11:30:00"}))
		db.Insert("incident", incidentRow(page, "resolved", "info", resolved))
		db.Insert("incident", incidentRow(page, "unpinned", "primary", kumaimporttest.Row{"pin": 0}))

		result := convert(t, db)

		require.Len(t, result.Document.StatusPages, 2)
		assert.Equal(t, []workspaceport.StatusPageIncident{
			{Title: "new", Message: "About new", Severity: "critical", CreatedAt: posted, UpdatedAt: posted},
			{Title: "edited", Message: "About edited", Severity: "warning", CreatedAt: posted, UpdatedAt: changed},
			{Title: "resolved", Message: "About resolved", Severity: "info", CreatedAt: posted, UpdatedAt: changed, ResolvedAt: &changed},
			{Title: "unpinned", Message: "About unpinned", Severity: "info", CreatedAt: posted, UpdatedAt: posted, ResolvedAt: &posted},
		}, result.Document.StatusPages[0].Incidents)
		assert.Equal(t, ref(other), result.Document.StatusPages[1].Ref)
		assert.Empty(t, result.Document.StatusPages[1].Incidents)
		assert.Empty(t, result.Notes)
	})
}

// Peekaping takes shorter titles and messages than Kuma, and what was cut is noted
func TestConvert_IncidentsThatDoNotFit(t *testing.T) {
	db := kumaimporttest.New(t, "2.5.3")
	page := db.Insert("status_page", pageRow("Public", nil))
	db.Insert("incident", incidentRow(page, strings.Repeat("ü", 200), "info", nil))
	db.Insert("incident", incidentRow(page, "long", "info", kumaimporttest.Row{"content": strings.Repeat("ü", 5001)}))
	db.Insert("incident", incidentRow(page, " ", "info", kumaimporttest.Row{"created_date": "someday"}))

	result := convert(t, db)

	incidents := result.Document.StatusPages[0].Incidents
	require.Len(t, incidents, 3)
	assert.Equal(t, strings.Repeat("ü", 150), incidents[0].Title)
	assert.Equal(t, strings.Repeat("ü", 5000), incidents[1].Message)
	assert.Equal(t, "Incident", incidents[2].Title)
	assert.WithinDuration(t, time.Now(), incidents[2].CreatedAt, time.Minute)
	assert.Len(t, notesOf(result, NoteNameChanged), 2)
	assert.Equal(t, []workspaceport.Change{{
		Kind: NoteValueChanged, Record: workspaceport.RecordStatusPage, Ref: ref(page), Name: "Public", Reason: "incident.content", From: "long",
	}}, notesOf(result, NoteValueChanged))
}
