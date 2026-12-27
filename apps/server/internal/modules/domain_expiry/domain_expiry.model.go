// Package domain_expiry warns a monitor's notification channels before the registration of its
// target's domain runs out (PP-416).
//
// A background pass (Service.Run), which one process runs at a time, looks each domain up once a day
// over RDAP and publishes DomainExpiry when one comes close to its expiry. It is no part of a
// check: a failed lookup never changes a monitor's status, and probes know nothing of it.
package domain_expiry

import (
	"math"
	"time"

	"peekaping/internal/modules/events"
)

// NotifyDays are the days before a domain expires at which its monitors' channels are notified,
// nearest first. They are notified once more when it has expired.
var NotifyDays = []int{1, 7, 14, 30}

// expired is the notified day of the notification that says the domain has expired
const expired = 0

// Reason is why a domain has no expiry date, or why the date known is not from the last lookup
type Reason string

const (
	// ReasonNone is a lookup that gave a date
	ReasonNone Reason = ""
	// ReasonNoDomain is a target with no registered domain: an IP address, a local name, or a
	// monitor type that has no such target
	ReasonNoDomain Reason = "no_domain"
	// ReasonUnsupported is a top-level domain whose registry has no RDAP server in IANA's list
	ReasonUnsupported Reason = "unsupported_tld"
	// ReasonNotFound is a domain its registry doesn't know
	ReasonNotFound Reason = "not_found"
	// ReasonNoDate is a registry that doesn't publish expiry dates
	ReasonNoDate Reason = "no_expiry_date"
	// ReasonFailed is a lookup that failed, which is tried again within the hour
	ReasonFailed Reason = "lookup_failed"
)

// State is what is known of a monitor's domain
type State struct {
	MonitorID string
	// Domain is the registered domain, empty for a target that has none
	Domain string
	// ExpiresAt and CheckedAt are the last date read and when it was read, nil until one was
	ExpiresAt    *time.Time
	CheckedAt    *time.Time
	NextLookupAt time.Time
	Reason       Reason
	// NotifiedDays is the nearest of NotifyDays that was notified, or expired. Nil is none yet.
	NotifiedDays *int
}

// Info is a monitor's domain as the API answers it
type Info struct {
	Domain        string     `json:"domain" doc:"The registered domain of the monitor's target. Empty when the target has none, such as an IP address." example:"example.com"`
	ExpiresAt     *time.Time `json:"expires_at" nullable:"true" doc:"When the domain's registration expires, as last read from its registry. Null when it isn't known."`
	DaysRemaining *int       `json:"days_remaining" nullable:"true" doc:"The days until the domain expires, rounded up, and 0 once it has expired. Null when the date isn't known." example:"42"`
	CheckedAt     *time.Time `json:"checked_at" nullable:"true" doc:"When the expiry date was last read. Null when it never was."`
	Reason        Reason     `json:"reason" enum:",no_domain,unsupported_tld,not_found,no_expiry_date,lookup_failed" doc:"Why the last lookup gave no expiry date, and empty when it gave one: no_domain (the target has no registered domain), unsupported_tld (the registry has no RDAP server), not_found (the registry doesn't know the domain), no_expiry_date (the registry doesn't publish it) or lookup_failed (tried again within the hour)." example:""`
}

// daysRemaining is the days from now until the domain expires, rounded up: a domain is 30 days from
// its expiry from the moment it is inside 30 days. It is 0 once the domain has expired.
func daysRemaining(expiresAt, now time.Time) int {
	return max(0, int(math.Ceil(expiresAt.Sub(now).Hours()/24)))
}

// DomainExpiry is published when a domain is close to its expiry, or has expired
var DomainExpiry = events.NewTopic("domain.expiry", func(e Event) string { return e.Domain })

// Event is a domain close to its expiry, for the monitors of one workspace that watch it
type Event struct {
	Domain    string    `json:"domain"`
	ExpiresAt time.Time `json:"expires_at"`
	// DaysRemaining is 0 for a domain that has expired
	DaysRemaining int `json:"days_remaining"`
	// MonitorIDs are the monitors whose channels are to be told
	MonitorIDs []string `json:"monitor_ids"`
	// NotifiedMonitorIDs are the other monitors on the domain, whose channels were told already: a
	// channel of theirs isn't told again because another monitor on the domain has it too
	NotifiedMonitorIDs []string `json:"notified_monitor_ids,omitempty"`
}
