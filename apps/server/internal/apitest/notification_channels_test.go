package apitest

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type channelResponse struct {
	ID     string   `json:"id"`
	Name   string   `json:"name"`
	Type   string   `json:"type"`
	Active bool     `json:"active"`
	Events []string `json:"events"`
}

func TestNotificationChannelsAPI_ManagesChannel(t *testing.T) {
	a := newAppWithAdmin(t)
	id := decode[created](t, a.request(t, http.MethodPost, "/api/v1/notification-channels", webhookChannelBody("On-call webhook"), a.withAPIKey), http.StatusCreated).ID
	path := "/api/v1/notification-channels/" + id

	got := decode[channelResponse](t, a.request(t, http.MethodGet, path, nil, a.asAdmin), http.StatusOK)
	assert.Equal(t, channelResponse{ID: id, Name: "On-call webhook", Type: "webhook", Active: true}, got)
	list := decode[[]channelResponse](t, a.request(t, http.MethodGet, "/api/v1/notification-channels", nil, a.asAdmin), http.StatusOK)
	require.Len(t, list, 1)
	assert.Equal(t, id, list[0].ID)

	decode[any](t, a.request(t, http.MethodPut, path, webhookChannelBody("Ops webhook"), a.asAdmin), http.StatusOK)
	assert.Equal(t, "Ops webhook", decode[channelResponse](t, a.request(t, http.MethodGet, path, nil, a.asAdmin), http.StatusOK).Name)
	decode[any](t, a.request(t, http.MethodPatch, path, webhookChannelBody("Pager webhook"), a.asAdmin), http.StatusOK)
	assert.Equal(t, "Pager webhook", decode[channelResponse](t, a.request(t, http.MethodGet, path, nil, a.asAdmin), http.StatusOK).Name)

	decode[any](t, a.request(t, http.MethodDelete, path, nil, a.asAdmin), http.StatusOK)
	assert.Equal(t, http.StatusNotFound, a.request(t, http.MethodGet, path, nil, a.asAdmin).Code)
}

func TestNotificationChannelsAPI_SelectsAndResetsEvents(t *testing.T) {
	a := newAppWithAdmin(t)
	const channels = "/api/v1/notification-channels"
	body := webhookChannelBody("Pager")
	created := decode[channelResponse](t, a.request(t, http.MethodPost, channels, with(body, "events", []string{"down"}), a.asAdmin), http.StatusCreated)
	path := channels + "/" + created.ID
	read := func() []string {
		return decode[channelResponse](t, a.request(t, http.MethodGet, path, nil, a.asAdmin), http.StatusOK).Events
	}

	assert.Equal(t, []string{"down"}, created.Events)
	decode[any](t, a.request(t, http.MethodPatch, path, map[string]any{"name": "Renamed"}, a.asAdmin), http.StatusOK)
	assert.Equal(t, []string{"down"}, read())
	saved := decode[channelResponse](t, a.request(t, http.MethodPut, path, webhookChannelBody("Old client"), a.asAdmin), http.StatusOK)
	assert.Equal(t, []string{"down"}, saved.Events)
	assert.Equal(t, []string{"down"}, read())

	for _, selection := range [][]string{{"down", "up"}, {}} {
		decode[any](t, a.request(t, http.MethodPatch, path, map[string]any{"events": selection}, a.asAdmin), http.StatusOK)
		assert.ElementsMatch(t, selection, read())
	}
	for _, selection := range [][]string{{"probe_offline"}, {}} {
		decode[any](t, a.request(t, http.MethodPut, path, with(body, "events", selection), a.asAdmin), http.StatusOK)
		assert.ElementsMatch(t, selection, read())
	}

	for _, invalid := range [][]string{{"dowm"}, {"down", "down"}} {
		assert.Equal(t, http.StatusBadRequest, a.request(t, http.MethodPost, channels, with(body, "events", invalid), a.asAdmin).Code)
		assert.Equal(t, http.StatusBadRequest, a.request(t, http.MethodPatch, path, map[string]any{"events": invalid}, a.asAdmin).Code)
	}
	assert.Empty(t, read())
}

func TestNotificationChannelsAPI_CreatesInactiveChannel(t *testing.T) {
	a := newAppWithAdmin(t)
	body := with(webhookChannelBody("Inactive webhook"), "active", false)

	created := decode[channelResponse](t, a.request(t, http.MethodPost, "/api/v1/notification-channels", body, a.asAdmin), http.StatusCreated)
	assert.False(t, created.Active)

	got := decode[channelResponse](t, a.request(t, http.MethodGet, "/api/v1/notification-channels/"+created.ID, nil, a.asAdmin), http.StatusOK)
	assert.False(t, got.Active)
}

func TestNotificationChannelsAPI_DefaultsChannelToActiveWhenActiveOmitted(t *testing.T) {
	a := newAppWithAdmin(t)
	body := webhookChannelBody("Default webhook")
	delete(body, "active")

	created := decode[channelResponse](t, a.request(t, http.MethodPost, "/api/v1/notification-channels", body, a.asAdmin), http.StatusCreated)
	assert.True(t, created.Active)

	got := decode[channelResponse](t, a.request(t, http.MethodGet, "/api/v1/notification-channels/"+created.ID, nil, a.asAdmin), http.StatusOK)
	assert.True(t, got.Active)
}

func TestNotificationChannelsAPI_UpdateFullDoesNotEnableInactiveChannelWhenActiveOmitted(t *testing.T) {
	a := newAppWithAdmin(t)
	createBody := webhookChannelBody("Inactive webhook")
	createBody["active"] = false
	created := decode[channelResponse](t, a.request(t, http.MethodPost, "/api/v1/notification-channels", createBody, a.asAdmin), http.StatusCreated)
	require.False(t, created.Active)

	updateBody := webhookChannelBody("Inactive webhook")
	delete(updateBody, "active")
	updated := decode[channelResponse](t, a.request(t, http.MethodPut, "/api/v1/notification-channels/"+created.ID, updateBody, a.asAdmin), http.StatusOK)
	assert.False(t, updated.Active)

	got := decode[channelResponse](t, a.request(t, http.MethodGet, "/api/v1/notification-channels/"+created.ID, nil, a.asAdmin), http.StatusOK)
	assert.False(t, got.Active)
}

func TestNotificationChannelsAPI_RejectsInvalidInput(t *testing.T) {
	a := newAppWithAdmin(t)
	id := decode[created](t, a.request(t, http.MethodPost, "/api/v1/notification-channels", webhookChannelBody("On-call webhook"), a.asAdmin), http.StatusCreated).ID

	unsupported := with(webhookChannelBody("Carrier pigeon"), "type", "carrier-pigeon")
	badConfig := with(webhookChannelBody("No URL"), "config", `{"webhook_content_type":"json"}`)
	// An SMTP channel whose To addresses are not addresses could never send: it is refused now, not at
	// the first incident
	badSMTP := with(with(webhookChannelBody("Bad mail"), "type", "smtp"), "config",
		`{"smtp_host":"127.0.0.1","smtp_port":25,"username":"mailer","password":"secret","from":"alerts@example.com","to":"oncall@example.com, not an address"}`)
	a.expectStatus(t, http.StatusBadRequest, []call{
		{"an SMTP channel whose To does not parse", http.MethodPost, "/api/v1/notification-channels", badSMTP},
		{"test of an SMTP channel whose To does not parse", http.MethodPost, "/api/v1/notification-channels/test", badSMTP},
		{"full update to an SMTP channel whose To does not parse", http.MethodPut, "/api/v1/notification-channels/" + id, badSMTP},
		{"malformed JSON", http.MethodPost, "/api/v1/notification-channels", "{"},
		{"unsupported type", http.MethodPost, "/api/v1/notification-channels", unsupported},
		{"config fails its type", http.MethodPost, "/api/v1/notification-channels", badConfig},
		{"test with an unsupported type", http.MethodPost, "/api/v1/notification-channels/test", unsupported},
		{"full update with malformed JSON", http.MethodPut, "/api/v1/notification-channels/" + id, "{"},
		{"full update with an unsupported type", http.MethodPut, "/api/v1/notification-channels/" + id, unsupported},
		{"full update with a config that fails its type", http.MethodPut, "/api/v1/notification-channels/" + id, badConfig},
		{"negative page", http.MethodGet, "/api/v1/notification-channels?page=-1", nil},
	})

	list := decode[[]channelResponse](t, a.request(t, http.MethodGet, "/api/v1/notification-channels", nil, a.asAdmin), http.StatusOK)
	require.Len(t, list, 1)
	assert.Equal(t, "On-call webhook", list[0].Name)
}

func TestNotificationChannelsAPI_SendsTestNotification(t *testing.T) {
	// The webhook listens on this machine, which the cloud's run blocks
	a := newAppWithAdmin(t, withBlockPrivateTargets(false))
	received := make(chan string, 1)
	hook := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		received <- string(body)
	}))
	t.Cleanup(hook.Close)
	channel := with(webhookChannelBody("On-call webhook"), "config", fmt.Sprintf(`{"webhook_url":%q,"webhook_content_type":"json"}`, hook.URL))

	decode[any](t, a.request(t, http.MethodPost, "/api/v1/notification-channels/test", channel, a.asAdmin), http.StatusOK)

	select {
	case body := <-received:
		assert.Contains(t, body, "This is a test notification from Peekaping")
	default:
		t.Fatal("the webhook received no test notification")
	}
}
