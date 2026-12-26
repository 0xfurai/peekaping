package apitest

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"peekaping/internal/config"
	"peekaping/internal/modules/domain_expiry"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type monitorWithDomainExpiry struct {
	ID                       string `json:"id"`
	DomainExpiryNotification *bool  `json:"domain_expiry_notification"`
}

type domainExpiryResponse struct {
	Domain        string     `json:"domain"`
	ExpiresAt     *time.Time `json:"expires_at"`
	DaysRemaining *int       `json:"days_remaining"`
	CheckedAt     *time.Time `json:"checked_at"`
	Reason        string     `json:"reason"`
}

func TestDomainExpiry_TheSettingIsOffByDefaultAndKeptByAnUpdateWithoutIt(t *testing.T) {
	a := newAppWithAdmin(t)
	body := httpMonitorBody("Checkout", "")
	setting := func(method, path string, body map[string]any, status int) bool {
		t.Helper()
		answer := decode[monitorWithDomainExpiry](t, a.request(t, method, path, body, a.asAdmin), status)
		require.NotNil(t, answer.DomainExpiryNotification)
		stored := decode[monitorWithDomainExpiry](t, a.request(t, http.MethodGet, monitorsPath+"/"+answer.ID, nil, a.asAdmin), http.StatusOK)
		assert.Equal(t, answer.DomainExpiryNotification, stored.DomainExpiryNotification, "the answer and what is stored")
		return *answer.DomainExpiryNotification
	}

	assert.False(t, setting(http.MethodPost, monitorsPath, body, http.StatusCreated), "off by default")

	id := decode[created](t, a.request(t, http.MethodPost, monitorsPath, with(body, "domain_expiry_notification", true), a.asAdmin), http.StatusCreated).ID
	path := monitorsPath + "/" + id
	assert.True(t, setting(http.MethodPut, path, body, http.StatusOK), "a full update without it")
	assert.True(t, setting(http.MethodPatch, path, map[string]any{"name": "Renamed"}, http.StatusOK), "a partial update without it")
	assert.False(t, setting(http.MethodPatch, path, map[string]any{"domain_expiry_notification": false}, http.StatusOK))
	assert.True(t, setting(http.MethodPut, path, with(body, "domain_expiry_notification", true), http.StatusOK))
	assert.False(t, setting(http.MethodPut, path, with(body, "domain_expiry_notification", false), http.StatusOK))
}

// The whole way: the setting, the lookup at the domain's registry, the webhook and the answer the
// monitor page shows
func TestDomainExpiry_AMonitorsChannelIsToldAndTheMonitorShowsTheDate(t *testing.T) {
	expiry := time.Now().Add(20 * 24 * time.Hour).UTC().Truncate(time.Second)
	var registry *httptest.Server
	registry = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/dns.json":
			_, _ = fmt.Fprintf(w, `{"services":[[["com"],["%s/com/"]]]}`, registry.URL)
		case "/com/domain/example.com":
			_, _ = fmt.Fprintf(w, `{"events":[{"eventAction":"expiration","eventDate":%q}]}`, expiry.Format(time.RFC3339))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(registry.Close)
	hook := startRequestReceiver(t)

	a := newAppWithAdmin(t, func(cfg *config.Config) { cfg.RDAPBootstrapURL = registry.URL + "/dns.json" }, withBlockPrivateTargets(false))
	a.takeNotificationsFromTheQueue(t)
	channelConfig, err := json.Marshal(map[string]any{"webhook_url": hook.url, "webhook_content_type": "json"})
	require.NoError(t, err)
	channel := decode[created](t, a.request(t, http.MethodPost, "/api/v1/notification-channels", with(webhookChannelBody("Hook"), "config", string(channelConfig)), a.asAdmin), http.StatusCreated).ID
	body := with(with(httpMonitorBody("Checkout", ""), "domain_expiry_notification", true), "notification_ids", []string{channel})
	body = with(body, "config", `{"url":"https://www.example.com","method":"GET","encoding":"json","accepted_statuscodes":["2XX"],"authMethod":"none"}`)
	id := decode[created](t, a.request(t, http.MethodPost, monitorsPath, body, a.asAdmin), http.StatusCreated).ID
	path := monitorsPath + "/" + id + "/domain-expiry"

	assert.Nil(t, decode[*domainExpiryResponse](t, a.request(t, http.MethodGet, path, nil, a.asAdmin), http.StatusOK), "null until it is looked up")

	check := func() {
		require.NoError(t, a.container.Invoke(func(s domain_expiry.Service) error { return s.Check(context.Background()) }))
	}
	check()
	check()

	info := decode[domainExpiryResponse](t, a.request(t, http.MethodGet, path, nil, a.asAdmin), http.StatusOK)
	assert.Equal(t, "example.com", info.Domain)
	assert.Empty(t, info.Reason)
	require.NotNil(t, info.ExpiresAt)
	assert.True(t, expiry.Equal(*info.ExpiresAt))
	assert.Equal(t, 20, *info.DaysRemaining)
	assert.NotNil(t, info.CheckedAt)

	require.Eventually(t, func() bool { return len(hook.received()) > 0 }, 10*time.Second, 20*time.Millisecond)
	time.Sleep(200 * time.Millisecond)
	received := hook.received()
	require.Len(t, received, 1, "one notification for the two checks")
	assert.Contains(t, string(received[0].body), "Domain example.com expires in 20 days")
}

func TestDomainExpiry_TheSettingIsPartOfAWorkspacesFile(t *testing.T) {
	a := newAppWithAdmin(t)
	target := a.emptyWorkspace(t, "Target", "target-owner@example.com")
	doc := docOf()
	on, off := docHTTPMonitor("m-on", "Watched"), docHTTPMonitor("m-off", "Unwatched")
	on.DomainExpiryNotification = true
	doc.Monitors = append(doc.Monitors, on, off)

	a.imported(t, doc, target.owner)

	exported := a.exportDocument(t, target.owner)
	assert.True(t, monitorNamed(t, exported, "Watched").DomainExpiryNotification)
	assert.False(t, monitorNamed(t, exported, "Unwatched").DomainExpiryNotification)
}
