package monitor

import (
	"crypto/rand"
	"encoding/json"
	"strings"

	"peekaping/internal/modules/heartbeat"
	"peekaping/internal/modules/shared"
	"peekaping/internal/utils"
)

type CreateUpdateDto struct {
	Type            string   `json:"type" validate:"required" example:"http"`
	Name            string   `json:"name" validate:"required,min=3" example:"My Monitor"`
	Icon            *string  `json:"icon,omitempty" validate:"omitempty,max=8,excludesall=\x00\r\n" doc:"Text icon, such as an emoji, shown beside the name on the monitor list and public status pages. Up to 8 characters. Omit to keep it on update or send an empty string to clear it." example:"🛒"`
	Interval        int      `json:"interval" validate:"min=20" example:"60"`
	MaxRetries      int      `json:"max_retries" validate:"min=0" example:"3"`
	RetryInterval   int      `json:"retry_interval" validate:"min=20" example:"60"`
	Timeout         int      `json:"timeout" validate:"min=16" example:"16"`
	ResendInterval  int      `json:"resend_interval" validate:"min=0" example:"10"`
	Active          bool     `json:"active" example:"true"`
	NotificationIds []string `json:"notification_ids" validate:"required" example:"6830ad485361f19c598d6d90"`
	TagIds          []string `json:"tag_ids" example:"6830ad485361f19c598d6d90,6830ad485361f19c598d6d91"`
	ProxyId         string   `json:"proxy_id" example:"6830ad485361f19c598d6d90"`
	Config          string   `json:"config"`
	PushToken       string   `json:"push_token" doc:"For a push monitor, the token of its push URL. When a create leaves it out here and in config.pushToken, the server generates one and returns it in push_token and in config.pushToken. A token you send is kept; when push_token and config.pushToken differ, push_token wins. A full update needs the same token here and in config.pushToken. Push tokens are unique across the install: a token another monitor holds is refused with 400 and the code PUSH_TOKEN_EXISTS." example:"3KQ7WBH2ZV5XJYPN4D6TFAE2GM"`
	// ProbeIDs are the probes that run the monitor, one or more. A create without it runs on the
	// default probes that run its type, the local probe when there are none, and an update without
	// it keeps the monitor's probes.
	ProbeIDs []string `json:"probe_ids" doc:"The probes that run the monitor's checks, by id: one or more, none twice, and each must run the monitor's type. Omitted on create (not an empty list), the monitor runs on the default probes that aren't disabled and run its type, which an instance admin chooses and which is local until then; omitted on update, it keeps its probes. A push or manual monitor runs on local only." example:"local"`
	// LocationRule and LocationThreshold are how many of the monitor's locations must be Down for
	// it to be Down. Without a rule a create is any and an update keeps the monitor's rule.
	LocationRule      shared.LocationRule `json:"location_rule,omitempty" enum:"any,all,at_least" doc:"How many of the monitor's locations must be Down for the monitor to be Down: any (one is enough), all (every location that counts) or at_least (location_threshold of them). Omitted on create, the rule is any; omitted on update, the monitor keeps its rule. Locations whose probe is offline, or that haven't reported, don't count." example:"any"`
	LocationThreshold *int                `json:"location_threshold,omitempty" doc:"With the at_least rule, how many locations must be Down: from 1 to the number of probes the monitor runs on. Required with at_least and not allowed with any other rule." example:"2"`
	// DomainExpiryNotification is off on a create without it, and an update without it keeps the
	// monitor's setting.
	DomainExpiryNotification *bool `json:"domain_expiry_notification,omitempty" doc:"Whether the monitor's notification channels are told when the registration of the target's domain expires in 30, 14, 7 and 1 days, and when it has expired. It has an effect for the monitor types http, http-keyword, http-json-query, tcp, ping, dns, grpc-keyword, smtp, mqtt, websocket and browser. Omitted on create, it is off; omitted on update, the monitor keeps its setting." example:"true"`
	// GroupID is the monitor group the monitor goes in
	GroupID *string `json:"group_id,omitempty" doc:"The monitor group the monitor is in, empty for none. Omitted on create, it is in none; omitted on update, it stays where it is."`

	// Slow response alert settings
	SlowResponseMode        shared.SlowResponseMode `json:"slow_response_mode,omitempty" enum:"off,fixed,baseline" doc:"Slow response notification mode while checks are Up: off (default), fixed (threshold in ms), or baseline (multiplier of 24h average)." example:"off"`
	SlowResponseThresholdMs *int                    `json:"slow_response_threshold_ms,omitempty" doc:"With fixed slow response mode, response time threshold in milliseconds (>= 1)." example:"500"`
	SlowResponseMultiplier  *float64                `json:"slow_response_multiplier,omitempty" doc:"With baseline slow response mode, multiplier over 24h average response time (> 1)." example:"2"`
	SlowResponseMinMs       *int                    `json:"slow_response_min_ms,omitempty" doc:"With baseline slow response mode, minimum response time floor in milliseconds (>= 0)." example:"100"`
	SlowResponseConsecutive *int                    `json:"slow_response_consecutive,omitempty" doc:"Consecutive slow Up checks before sending a slow response notification (default 3, >= 1)." example:"3"`

	// UpsideDown turns the monitor's results around
	UpsideDown *bool `json:"upside_down,omitempty" doc:"Whether a check that fails counts as Up and one that passes as Down. Omitted on create, it is false; omitted on update, the monitor keeps its setting. It can't be combined with slow response alerts." example:"false"`

	activeSet bool
}

// UnmarshalJSON records whether active was present so create requests can apply
// the historical default without changing full-update semantics.
func (dto *CreateUpdateDto) UnmarshalJSON(data []byte) error {
	type plain CreateUpdateDto
	*dto = CreateUpdateDto{}
	if err := json.Unmarshal(data, (*plain)(dto)); err != nil {
		return err
	}
	var err error
	dto.activeSet, err = utils.HasJSONKey(data, "active")
	return err
}

// ApplyCreateDefaults keeps omitted active fields active for create requests, and gives a push
// monitor a push token when the request has none.
// Full updates keep their existing zero-value semantics.
func (dto *CreateUpdateDto) ApplyCreateDefaults() {
	if dto == nil {
		return
	}
	if !dto.activeSet {
		dto.Active = true
	}
	if dto.Type == pushMonitorType {
		dto.applyPushToken()
	}
}

// pushMonitorType is the type of a push monitor.
const pushMonitorType = "push"

// NewPushToken makes a push token the way a create without one does
func NewPushToken() string { return rand.Text() }

// ApplyPushToken is the push token part of ApplyCreateDefaults, for a caller that sets Active
// itself: a push monitor gets one token in push_token and config.pushToken, a new one when it has
// none.
func (dto *CreateUpdateDto) ApplyPushToken() {
	if dto != nil && dto.Type == pushMonitorType {
		dto.applyPushToken()
	}
}

// applyPushToken makes push_token and config.pushToken one token: push_token, else the one in
// the config, else a new one. A config that isn't a JSON object with a text token is left as it
// is, so the validation rejects it.
func (dto *CreateUpdateDto) applyPushToken() {
	config, configToken, ok := dto.pushConfig()
	if !ok {
		return
	}

	token := dto.PushToken
	if token == "" {
		token = configToken
	}
	if token == "" {
		token = NewPushToken()
	}
	dto.PushToken = token
	if configToken == token {
		return
	}

	encoded, err := json.Marshal(token)
	if err != nil {
		return
	}
	config["pushToken"] = encoded
	if updated, err := json.Marshal(config); err == nil {
		dto.Config = string(updated)
	}
}

// pushConfig reads the config as a JSON object, and the push token in it. It is false for a config
// that isn't an object, and for a token that isn't text.
func (dto *CreateUpdateDto) pushConfig() (config map[string]json.RawMessage, token string, ok bool) {
	config = map[string]json.RawMessage{}
	if strings.TrimSpace(dto.Config) != "" {
		if err := json.Unmarshal([]byte(dto.Config), &config); err != nil {
			return nil, "", false
		}
		if config == nil {
			config = map[string]json.RawMessage{}
		}
	}
	if raw, found := config["pushToken"]; found {
		if err := json.Unmarshal(raw, &token); err != nil {
			return nil, "", false
		}
	}
	return config, token, true
}

type PartialUpdateDto struct {
	Name            *string                  `json:"name,omitempty" example:"My Monitor"`
	Icon            *string                  `json:"icon,omitempty" validate:"omitempty,max=8,excludesall=\x00\r\n" doc:"Text icon, such as an emoji, shown beside the name on the monitor list and public status pages. Up to 8 characters. Omit to keep it on update or send an empty string to clear it." example:"🛒"`
	Interval        *int                     `json:"interval,omitempty" validate:"omitempty,min=20" example:"60"`
	Timeout         *int                     `json:"timeout,omitempty" validate:"omitempty,min=16" example:"16"`
	Type            *string                  `json:"type,omitempty" example:"http"`
	MaxRetries      *int                     `json:"max_retries,omitempty" example:"3"`
	RetryInterval   *int                     `json:"retry_interval,omitempty" validate:"omitempty,min=20" example:"60"`
	ResendInterval  *int                     `json:"resend_interval,omitempty" example:"10"`
	Active          *bool                    `json:"active,omitempty" example:"true"`
	NotificationIds []string                 `json:"notification_ids,omitempty" example:"6830ad485361f19c598d6d90"`
	TagIds          []string                 `json:"tag_ids,omitempty" example:"6830ad485361f19c598d6d90,6830ad485361f19c598d6d91"`
	ProxyId         *string                  `json:"proxy_id,omitempty" example:"6830ad485361f19c598d6d90"`
	GroupID         *string                  `json:"group_id,omitempty" doc:"The monitor group to move the monitor into, empty for none. Omitted, the monitor stays where it is."`
	Status          *heartbeat.MonitorStatus `json:"status,omitempty" example:"1"`
	Config          *string                  `json:"config,omitempty"`
	PushToken       *string                  `json:"push_token,omitempty"`
	// ProbeIDs are the probes that run the monitor, one or more. Without it the monitor keeps its
	// probes.
	ProbeIDs []string `json:"probe_ids,omitempty" doc:"The probes that run the monitor's checks, by id: one or more, none twice, and each must run the monitor's type. Omitted, the monitor keeps its probes. A push or manual monitor runs on local only." example:"local"`
	// LocationRule and LocationThreshold replace the monitor's location rule. Sent alone, a
	// threshold changes the one the monitor's at_least rule has. Without either, the monitor keeps
	// its rule, which is checked against the probes it has after the update.
	LocationRule      *shared.LocationRule `json:"location_rule,omitempty" enum:"any,all,at_least" doc:"How many of the monitor's locations must be Down for the monitor to be Down: any, all or at_least. Omitted, the monitor keeps its rule." example:"any"`
	LocationThreshold *int                 `json:"location_threshold,omitempty" doc:"With the at_least rule, how many locations must be Down: from 1 to the number of probes the monitor runs on. Sent with a rule other than at_least it is rejected; a rule sent without it has none." example:"2"`
	// DomainExpiryNotification replaces the setting. Without it the monitor keeps its own.
	DomainExpiryNotification *bool `json:"domain_expiry_notification,omitempty" doc:"Whether the monitor's notification channels are told when the registration of the target's domain expires in 30, 14, 7 and 1 days, and when it has expired. It has an effect for the monitor types http, http-keyword, http-json-query, tcp, ping, dns, grpc-keyword, smtp, mqtt, websocket and browser. Omitted, the monitor keeps its setting." example:"true"`

	SlowResponseMode        *shared.SlowResponseMode `json:"slow_response_mode,omitempty" enum:"off,fixed,baseline" doc:"Slow response notification mode: off, fixed or baseline." example:"off"`
	SlowResponseThresholdMs *int                     `json:"slow_response_threshold_ms,omitempty" doc:"With fixed slow response mode, response time threshold in milliseconds (>= 1)." example:"500"`
	SlowResponseMultiplier  *float64                 `json:"slow_response_multiplier,omitempty" doc:"With baseline slow response mode, multiplier over 24h average response time (> 1)." example:"2"`
	SlowResponseMinMs       *int                     `json:"slow_response_min_ms,omitempty" doc:"With baseline slow response mode, minimum response time floor in milliseconds (>= 0)." example:"100"`
	SlowResponseConsecutive *int                     `json:"slow_response_consecutive,omitempty" doc:"Consecutive slow Up checks before alerting (>= 1)." example:"3"`

	UpsideDown *bool `json:"upside_down,omitempty" doc:"Whether a check that fails counts as Up and one that passes as Down. Omitted, the monitor keeps its setting. It can't be combined with slow response alerts." example:"false"`
}

// UptimeStatsDto represents uptime percentages for various periods
// All values are percentages (0-100)
type UptimeStatsDto struct {
	Uptime24h  float64 `json:"24h"`
	Uptime7d   float64 `json:"7d"`
	Uptime30d  float64 `json:"30d"`
	Uptime365d float64 `json:"365d"`
}

// MonitorResponseDto is a monitor as the API returns it: the monitor itself and the IDs of the
// notification channels and tags linked to it. A monitor with none gets empty lists.
type MonitorResponseDto struct {
	shared.Monitor
	// TypeDisabled repeats shared.Monitor.TypeDisabled, which the monitor's own JSON leaves out, as
	// type_disabled
	TypeDisabled bool `json:"type_disabled" doc:"True when the monitor's type is turned off on this install (DISABLED_MONITOR_TYPES). The monitor is kept and listed, but it is not checked, and nothing notifies for it; its active setting is left as it is, so it runs again if the type is turned back on. Such a monitor can still be edited, but not given a disabled type." example:"false"`
	// OverLimit repeats shared.Monitor.OverLimit as over_limit
	OverLimit       bool     `json:"over_limit" doc:"True when the monitor is active but past its workspace's limit of active monitors: the newest active monitors past the limit are not checked, and nothing notifies for them. Lowering a limit pauses and deletes nothing, so the monitor keeps its active setting and runs again once it is within the limit, when the limit is raised or an older monitor is paused or deleted." example:"false"`
	NotificationIds []string `json:"notification_ids" nullable:"false" example:"6830ad485361f19c598d6d90"`
	TagIds          []string `json:"tag_ids" nullable:"false" example:"6830ad485361f19c598d6d90,6830ad485361f19c598d6d91"`
}

// StatPointsSummaryDto represents stat points and summary for a period
type StatPointsSummaryDto struct {
	ProbeID string       `json:"probe_id,omitempty" doc:"The probe the figures count. Omitted when they count every probe's checks." example:"local"`
	Points  []*StatPoint `json:"points"`
	MaxPing *float64     `json:"maxPing"`
	MinPing *float64     `json:"minPing"`
	AvgPing *float64     `json:"avgPing"`
	Uptime  *float64     `json:"uptime"`
}

// CustomUptimeStatsDto represents uptime percentages for 24h, 30d, 365d
// All values are percentages (0-100), or null for a period with no Up or Down heartbeat
type CustomUptimeStatsDto struct {
	ProbeID    string   `json:"probe_id,omitempty" doc:"The probe the percentages count. Omitted when they count every probe's checks." example:"local"`
	Uptime24h  *float64 `json:"24h" doc:"The uptime over the last 24 hours, in percent. Null when the period has no Up or Down heartbeat."`
	Uptime7d   *float64 `json:"7d" doc:"The uptime over the last 7 days, in percent. Null when the period has no Up or Down heartbeat."`
	Uptime30d  *float64 `json:"30d" doc:"The uptime over the last 30 days, in percent. Null when the period has no Up or Down heartbeat."`
	Uptime365d *float64 `json:"365d" doc:"The uptime over the last 365 days, in percent. Null when the period has no Up or Down heartbeat."`
}
