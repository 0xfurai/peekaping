package monitor

import (
	"peekaping/internal/httpx"
)

type FindAllParams struct {
	Q       string `query:"q" doc:"Search query"`
	Page    int    `query:"page" doc:"Page number" default:"0" minimum:"0"`
	Limit   int    `query:"limit" doc:"Items per page" default:"10" minimum:"1" maximum:"1000"`
	Active  bool   `query:"active" doc:"Active status"`
	Status  int    `query:"status" doc:"Status"`
	TagIds  string `query:"tag_ids" doc:"Comma-separated list of tag IDs to filter by"`
	Type    string `query:"type" doc:"Monitor type to filter by"`
	GroupID string `query:"group_id" doc:"A monitor group's ID for the monitors directly in it, or none for the ungrouped ones. With it the monitors are ordered by position and then newest first; without it, newest first."`
}
type FindAllInput = httpx.Input[httpx.NoBody, FindAllParams]

type CreateParams struct {
}
type CreateInput = httpx.Input[*CreateUpdateDto, CreateParams]

type FindByIDParams struct {
	Id string `path:"id" doc:"Monitor ID" required:"true"`
}
type FindByIDInput = httpx.Input[httpx.NoBody, FindByIDParams]

type UpdateFullParams struct {
	Id string `path:"id" doc:"Monitor ID" required:"true"`
}
type UpdateFullInput = httpx.Input[CreateUpdateDto, UpdateFullParams]

type UpdatePartialParams struct {
	Id string `path:"id" doc:"Monitor ID" required:"true"`
}
type UpdatePartialInput = httpx.Input[PartialUpdateDto, UpdatePartialParams]

type MoveParams struct {
	Id string `path:"id" doc:"Monitor ID" required:"true"`
}
type MoveInput = httpx.Input[MoveDto, MoveParams]

type DeleteParams struct {
	Id string `path:"id" doc:"Monitor ID" required:"true"`
}
type DeleteInput = httpx.Input[httpx.NoBody, DeleteParams]

type FindByMonitorIDPaginatedParams struct {
	Id        string `path:"id" doc:"Monitor ID" required:"true"`
	Limit     int    `query:"limit" doc:"Number of heartbeats per page" default:"50" minimum:"1" maximum:"1000"`
	Page      int    `query:"page" doc:"Page number (default 0)" default:"0" minimum:"0"`
	Important bool   `query:"important" doc:"Filter by important heartbeats only"`
	Reverse   bool   `query:"reverse" doc:"Reverse the order of heartbeats"`
	ProbeID   string `query:"probe_id" doc:"Only the heartbeats this probe made, by probe id. Omitted, the heartbeats of every probe." example:"local"`
}
type FindByMonitorIDPaginatedInput = httpx.Input[httpx.NoBody, FindByMonitorIDPaginatedParams]

type GetStatPointsParams struct {
	Id          string `path:"id" doc:"Monitor ID" required:"true"`
	Since       string `query:"since" doc:"Start time (RFC3339)" required:"true" format:"date-time"`
	Until       string `query:"until" doc:"End time (RFC3339, default now)" format:"date-time"`
	Granularity string `query:"granularity" doc:"Granularity (minute, hour, day)"`
	ProbeID     string `query:"probe_id" doc:"Only the checks this probe ran, by probe id. Omitted, the checks of every probe count." example:"local"`
}
type GetStatPointsInput = httpx.Input[httpx.NoBody, GetStatPointsParams]

type GetUptimeStatsParams struct {
	Id      string `path:"id" doc:"Monitor ID" required:"true"`
	ProbeID string `query:"probe_id" doc:"Only the checks this probe ran, by probe id. Omitted, the checks of every probe count." example:"local"`
}
type GetUptimeStatsInput = httpx.Input[httpx.NoBody, GetUptimeStatsParams]

type FindByIDsParams struct {
	Ids string `query:"ids" doc:"Comma-separated list of monitor IDs" required:"true"`
}
type FindByIDsInput = httpx.Input[httpx.NoBody, FindByIDsParams]

type ResetMonitorDataParams struct {
	Id string `path:"id" doc:"Monitor ID" required:"true"`
}
type ResetMonitorDataInput = httpx.Input[httpx.NoBody, ResetMonitorDataParams]

type GetTLSInfoParams struct {
	Id string `path:"id" doc:"Monitor ID" required:"true"`
}
type GetTLSInfoInput = httpx.Input[httpx.NoBody, GetTLSInfoParams]

type GetDomainExpiryParams struct {
	Id string `path:"id" doc:"Monitor ID" required:"true"`
}
type GetDomainExpiryInput = httpx.Input[httpx.NoBody, GetDomainExpiryParams]

// MonitorTypeDisabledResponse is the answer to a write that gives a monitor a type this install
// turns off. It is a 400 with the usual message, which names the type, and the reason in a code.
type MonitorTypeDisabledResponse struct {
	Message string                    `json:"message" example:"docker monitors are turned off on this install"`
	Data    httpx.Null                `json:"data"`
	Error   *MonitorTypeDisabledError `json:"error"`
}

// IntervalTooShortResponse is the answer to a write whose interval or retry interval is below the
// install's MIN_CHECK_INTERVAL. It is a 400 with the usual message, which names the field and the
// minimum, and the reason in a code.
type IntervalTooShortResponse struct {
	Message string                 `json:"message" example:"interval of 30 s is below the minimum of 60 seconds"`
	Data    httpx.Null             `json:"data"`
	Error   *IntervalTooShortError `json:"error"`
}

// PushTokenErrorResponse is the answer to a write with a push token that another monitor holds.
// It is a 400 like the other refusals of the write, with the reason in a code, as a status page
// domain that another page holds is.
type PushTokenErrorResponse struct {
	Error *PushTokenAlreadyUsedError `json:"error"`
}
