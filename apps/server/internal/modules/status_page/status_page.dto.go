package status_page

import (
	"peekaping/internal/modules/domain_status_page"
	"peekaping/internal/modules/shared"
	"time"
)

// StatusPageSectionDTO is a section as a create or an update gives it
type StatusPageSectionDTO struct {
	Name       string   `json:"name" validate:"required,max=150" doc:"1 to 150 characters, not blank" example:"Website"`
	MonitorIDs []string `json:"monitor_ids,omitempty" doc:"The section's monitors in order. Each is on the page, whether monitor_ids lists it or not, and in one section only."`
}

// StatusPageSectionResponseDTO is a section of a page with its monitors, as a member reads it
type StatusPageSectionResponseDTO struct {
	ID         string   `json:"id"`
	Name       string   `json:"name" example:"Website"`
	MonitorIDs []string `json:"monitor_ids" nullable:"false" doc:"The section's monitors in order"`
}

// PublicSectionDTO is a section of a public page. The public monitors say which of them are in it.
type PublicSectionDTO struct {
	ID   string `json:"id"`
	Name string `json:"name" example:"Website"`
}

// PublicStatusPageDTO is a published status page as a visitor reads it
type PublicStatusPageDTO struct {
	*Model
	Sections  []*PublicSectionDTO  `json:"sections" nullable:"false" doc:"The page's sections in order"`
	Incidents []*PublicIncidentDTO `json:"incidents" nullable:"false" doc:"The page's open incidents, newest first"`
}

// UnlockStatusPageDTO is the password a visitor enters to read a page
type UnlockStatusPageDTO struct {
	Password string `json:"password"`
}

// UnlockedStatusPageDTO is what lets a visitor who entered the password read the page
type UnlockedStatusPageDTO struct {
	Token     string    `json:"token" doc:"Sent as X-Status-Page-Token with the requests of this page"`
	ExpiresAt time.Time `json:"expires_at" doc:"When the token stops working. It stops earlier when the page's password changes."`
}

type CreateStatusPageDTO struct {
	Slug              string `json:"slug" validate:"required,min=3"`
	Title             string `json:"title" validate:"required,min=3"`
	Description       string `json:"description"`
	Icon              string `json:"icon"`
	Theme             string `json:"theme"`
	Published         bool   `json:"published"`
	ShowLocations     bool   `json:"show_locations" doc:"List each location of a monitor that runs on several probes on the public page. Off by default."`
	SearchEngineIndex bool   `json:"search_engine_index"`
	ShowTags          bool   `json:"show_tags"`
	Password          string `json:"password,omitempty" doc:"The password a visitor needs to read the public page, 8 characters or more and at most 72 bytes. Without one anyone can read it. It is stored as a hash and never answered."`
	// PasswordHash is a password stored already, which an import carries over. No request has it.
	PasswordHash          string   `json:"-"`
	FooterText            string   `json:"footer_text"`
	CustomCSS             string   `json:"custom_css" doc:"CSS the public page applies, at most 50000 characters. It can't load anything: @import, image-set(), image(), src() and a url() that is not a data: URL or a #fragment answer 400."`
	ShowPoweredBy         bool     `json:"show_powered_by"`
	GoogleAnalyticsTagID  string   `json:"google_analytics_tag_id"`
	ShowCertificateExpiry bool     `json:"show_certificate_expiry"`
	AutoRefreshInterval   int      `json:"auto_refresh_interval"`
	MonitorIDs            []string `json:"monitor_ids,omitempty" doc:"Every monitor of the page, in order"`
	Domains               []string `json:"domains,omitempty"`
	// Sections are the page's sections in order
	Sections []StatusPageSectionDTO `json:"sections,omitempty" doc:"The page's sections in order"`
}

type UpdateStatusPageDTO struct {
	Slug                  *string   `json:"slug,omitempty"`
	Title                 *string   `json:"title,omitempty"`
	Description           *string   `json:"description,omitempty"`
	Icon                  *string   `json:"icon,omitempty"`
	Theme                 *string   `json:"theme,omitempty"`
	Published             *bool     `json:"published,omitempty"`
	ShowLocations         *bool     `json:"show_locations,omitempty" doc:"List each location of a monitor that runs on several probes on the public page."`
	SearchEngineIndex     *bool     `json:"search_engine_index,omitempty"`
	ShowTags              *bool     `json:"show_tags,omitempty"`
	Password              *string   `json:"password,omitempty" doc:"Changes the password of the public page: 8 characters or more and at most 72 bytes. An empty one removes it, and without the field it stays. Visitors who entered the old one are asked again."`
	FooterText            *string   `json:"footer_text,omitempty"`
	CustomCSS             *string   `json:"custom_css,omitempty" doc:"CSS the public page applies, at most 50000 characters. It can't load anything: @import, image-set(), image(), src() and a url() that is not a data: URL or a #fragment answer 400."`
	ShowPoweredBy         *bool     `json:"show_powered_by,omitempty"`
	GoogleAnalyticsTagID  *string   `json:"google_analytics_tag_id,omitempty"`
	ShowCertificateExpiry *bool     `json:"show_certificate_expiry,omitempty"`
	AutoRefreshInterval   *int      `json:"auto_refresh_interval,omitempty"`
	MonitorIDs            *[]string `json:"monitor_ids,omitempty" doc:"Every monitor of the page, in order. Without sections, those no longer listed leave the page and their section, and new ones are in no section."`
	Domains               *[]string `json:"domains,omitempty"`
	// Sections replace the page's sections
	Sections *[]StatusPageSectionDTO `json:"sections,omitempty" doc:"Replaces the page's sections, in order; an empty list removes them. Without monitor_ids the page keeps its monitors. With monitor_ids the page holds the monitors either one lists."`
}

type StatusPageWithMonitorsResponseDTO struct {
	ID                    string    `json:"id"`
	Slug                  string    `json:"slug"`
	Title                 string    `json:"title"`
	Description           string    `json:"description"`
	Icon                  string    `json:"icon"`
	Theme                 string    `json:"theme"`
	Published             bool      `json:"published"`
	ShowLocations         bool      `json:"show_locations"`
	SearchEngineIndex     bool      `json:"search_engine_index"`
	ShowTags              bool      `json:"show_tags"`
	PasswordProtected     bool      `json:"password_protected" doc:"Whether the public page asks for a password. The password itself is never answered."`
	CreatedAt             time.Time `json:"created_at"`
	UpdatedAt             time.Time `json:"updated_at"`
	FooterText            string    `json:"footer_text"`
	CustomCSS             string    `json:"custom_css"`
	ShowPoweredBy         bool      `json:"show_powered_by"`
	GoogleAnalyticsTagID  string    `json:"google_analytics_tag_id"`
	ShowCertificateExpiry bool      `json:"show_certificate_expiry"`
	AutoRefreshInterval   int       `json:"auto_refresh_interval"`
	MonitorIDs            []string  `json:"monitor_ids" doc:"Every monitor of the page in the order it shows them: those in no section first, and then section by section"`
	Domains               []string  `json:"domains"`
	// Sections are the page's sections in order
	Sections []*StatusPageSectionResponseDTO `json:"sections" nullable:"false" doc:"The page's sections in order"`
}

type PublicMonitorDTO struct {
	ID     string `json:"id"`
	Type   string `json:"type" validate:"required" example:"http"`
	Name   string `json:"name" example:"Monitor"`
	Icon   string `json:"icon,omitempty" example:"🛒"`
	Active bool   `json:"active" doc:"False for a paused monitor, and for one whose type is turned off on this install (DISABLED_MONITOR_TYPES), which is not checked"`
	// Status is the monitor's own status, which is not the status of its latest heartbeat once the
	// monitor runs on several probes.
	Status shared.MonitorStatus `json:"status" doc:"The monitor's status: 0 Down, 1 Up, 2 Pending, 3 Maintenance" example:"1"`
	// SectionID is the section of the page the monitor is in
	SectionID string `json:"section_id" doc:"The section of the status page the monitor is in, empty for none"`
}

type PublicHeartbeatDTO struct {
	ID      string               `json:"id"`
	Status  shared.MonitorStatus `json:"status"`
	Time    time.Time            `json:"time"`
	EndTime time.Time            `json:"end_time"`
	Ping    int                  `json:"ping"`
}

// PublicLocationDTO is one location of a monitor on a status page that shows them: the probe's name
// and the monitor's results from that probe alone. It names no probe id and says nothing about the
// probe's connection.
type PublicLocationDTO struct {
	Name       string                `json:"name" example:"Frankfurt"`
	Status     shared.MonitorStatus  `json:"status" doc:"The status of this location's latest heartbeat: 0 Down, 1 Up, 2 Pending, 3 Maintenance. Pending until the probe reports." example:"1"`
	Uptime24h  *float64              `json:"uptime_24h" nullable:"true" doc:"The uptime of this location over the last 24 hours, in percent. Null when it could not be read, or when the location has no Up or Down heartbeat in that period."`
	Heartbeats []*PublicHeartbeatDTO `json:"heartbeats"`
}

type MonitorWithHeartbeatsAndUptimeDTO struct {
	*PublicMonitorDTO
	Heartbeats []*PublicHeartbeatDTO `json:"heartbeats"`
	Uptime24h  *float64              `json:"uptime_24h" nullable:"true" doc:"The uptime of this monitor over the last 24 hours, in percent. Null when it has no heartbeat in that period."`
	// Locations are listed only when the status page shows them and the monitor runs on more than
	// one probe.
	Locations []*PublicLocationDTO `json:"locations,omitempty" doc:"One entry for each probe the monitor runs on, local first and then by name. Present only when the status page shows locations and the monitor runs on more than one probe."`
}

// DomainStatusesDTO is the custom domains of a status page with their verification state (PP-165)
type DomainStatusesDTO struct {
	// VerificationRequired is whether the install makes a domain prove it points at Peekaping
	// before it serves (VERIFY_CUSTOM_DOMAINS). When it is off, a pending domain serves all the same.
	VerificationRequired bool                         `json:"verificationRequired"`
	Domains              []*domain_status_page.Status `json:"domains" nullable:"false"`
}
