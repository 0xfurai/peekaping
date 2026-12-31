package kumaimport

import (
	"testing"

	"peekaping/internal/kumaimport/kumaimporttest"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestMonitor_BrowserSettings(t *testing.T) {
	db := kumaimporttest.New(t, "3.0.0-beta.1")
	db.Exec(`INSERT INTO remote_browser (id, name, url) VALUES (7, 'b', 'ws://b?token=hush')`)

	m, notes := importRow(t, db, kumaRow("real-browser", kumaimporttest.Row{
		"url": " https://shop.example.com ", "remote_browser": 7, "screenshot_delay": 1500,
	}))

	require.NotNil(t, m, "left out: %v", notes)
	assert.JSONEq(t, `{"url":"https://shop.example.com","accepted_statuscodes":["2XX","3XX"],"keyword":"","ignore_tls_errors":false}`, string(m.Config))
	assert.Subset(t, said(notes), []string{droppedNote("remote_browser", ""), droppedNote("screenshot_delay", "1500")})
	for _, note := range said(notes) {
		assert.NotContains(t, note, "hush")
	}
}
