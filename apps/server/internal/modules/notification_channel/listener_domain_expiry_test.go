package notification_channel

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"peekaping/internal/modules/domain_expiry"
	"peekaping/internal/modules/events"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func (f *listenerFixture) publishDomainExpiry(event domain_expiry.Event) {
	require.NoError(f.t, events.Publish(context.Background(), f.bus, domain_expiry.DomainExpiry, event))
}

func domainExpiry(days int, monitorIDs ...string) domain_expiry.Event {
	return domain_expiry.Event{
		Domain: "example.com", ExpiresAt: time.Date(2027, 3, 15, 9, 30, 0, 0, time.UTC), DaysRemaining: days, MonitorIDs: monitorIDs,
	}
}

func TestListener_DomainExpiryTellsEachChannelOnce(t *testing.T) {
	f := newListenerFixture(t)
	provider := &recordingProvider{}
	f.addProvider("test", provider)
	f.addMonitor("mon-1", "Website")
	f.addMonitor("mon-2", "Public API")
	f.addMonitor("mon-3", "Without channels")
	f.attach("mon-1", testChannel("a", "test"))
	f.attach("mon-1", testChannel("b", "test"))
	f.attach("mon-2", testChannel("b", "test"))
	f.attach("mon-2", testChannel("c", "test"))

	f.publishDomainExpiry(domainExpiry(14, "mon-1", "mon-2", "mon-3", "deleted"))

	message := "Domain example.com expires in 14 days\n\nExpires on: 2027-03-15 09:30 UTC\nMonitors: Website, Public API"
	assert.Equal(t, map[string][]string{
		channelConfig("a"): {message}, channelConfig("b"): {message}, channelConfig("c"): {message},
	}, provider.sentMessagesByChannel())
	for _, sent := range provider.sent {
		assert.Equal(t, "example.com", sent.monitor.ExpiringDomain, "the incident is the domain's")
		assert.Nil(t, sent.heartbeat)
	}
}

func TestListener_DomainExpirySkipsTheChannelsThatWereTold(t *testing.T) {
	f := newListenerFixture(t)
	provider := &recordingProvider{}
	f.addProvider("test", provider)
	f.addMonitor("told", "Website")
	f.addMonitor("new", "Public API")
	f.attach("told", testChannel("a", "test"))
	f.attach("new", testChannel("a", "test"))
	f.attach("new", testChannel("b", "test"))
	event := domainExpiry(1, "new")
	event.NotifiedMonitorIDs = []string{"told"}

	f.publishDomainExpiry(event)

	assert.Equal(t, map[string][]string{
		channelConfig("b"): {"Domain example.com expires within 1 day\n\nExpires on: 2027-03-15 09:30 UTC\nMonitor: Public API"},
	}, provider.sentMessagesByChannel())
}

func TestListener_DomainExpirySendsNothingWhenTheLinksCannotBeRead(t *testing.T) {
	f := newListenerFixture(t)
	provider := &recordingProvider{}
	f.addProvider("test", provider)
	f.addMonitor("mon-1", "Website")
	f.attach("mon-1", testChannel("a", "test"))
	f.links.err = errors.New("database is locked")
	event := domainExpiry(1, "mon-1")
	event.NotifiedMonitorIDs = []string{"mon-1"}

	f.publishDomainExpiry(event)

	assert.Empty(t, provider.sentMessages())
}

func TestDomainExpiryMessage(t *testing.T) {
	assert.Equal(t, "Domain example.com has expired\n\nExpired on: 2027-03-15 09:30 UTC\nMonitor: Website", domainExpiryMessage(domainExpiry(0), []string{"Website"}))

	var names []string
	for i := range 12 {
		names = append(names, fmt.Sprintf("M%d", i))
	}
	assert.Contains(t, domainExpiryMessage(domainExpiry(7), names), "\nMonitors: M0, M1, M2, M3, M4, M5, M6, M7, M8, M9 (+2 more)")
}
