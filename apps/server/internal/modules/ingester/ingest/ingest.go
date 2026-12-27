// Package ingest is the contract between what runs a check and what stores its result: the Result
// of a check, the Service that takes it, and the wrapper that has a monitor's results taken one at
// a time, in order. It has no storage behind it, so the remote probe's scheduler uses it too.
// Package ingester has the Service that stores a result.
package ingest

import (
	"context"
	"strings"
	"time"

	"peekaping/internal/modules/shared"
	"peekaping/internal/modules/workspace/workspaceid"
)

// Result is the outcome of one check, or of one push to a push monitor, with the monitor
// settings the ingest logic reads.
type Result struct {
	// ProbeID is the probe that ran the check, stored on the heartbeat. A result that names none
	// is the local probe's.
	ProbeID string
	// InstanceID is the probe instance that ran the check, from the probe protocol's
	// X-Probe-Instance header. Empty for what no probe instance ran: the peekaping process's own
	// checks in single mode, and pushes. The heartbeat then stores no instance.
	InstanceID string
	MonitorID  string
	// WorkspaceID is the workspace of the monitor, for what the ingest logic reads of the
	// workspace without loading the monitor: the certificate expiry days. The results a remote
	// probe sends carry none; the server builds its own from the monitor.
	WorkspaceID       workspaceid.ID
	MonitorName       string
	MonitorType       string
	MonitorInterval   int
	MonitorTimeout    int
	MonitorMaxRetries int
	MonitorRetryInt   int
	MonitorResendInt  int
	// MonitorLocationRule and MonitorLocationThreshold are the monitor's location rule. No rule
	// means any.
	MonitorLocationRule            shared.LocationRule
	MonitorLocationThreshold       int
	MonitorSlowResponseMode        shared.SlowResponseMode
	MonitorSlowResponseThresholdMs *int
	MonitorSlowResponseMultiplier  *float64
	MonitorSlowResponseMinMs       *int
	MonitorSlowResponseConsecutive int
	// MonitorUpsideDown is whether the monitor turns its results around. Status, Message and PingMs
	// are what the check found all the same: Judged has them turned.
	MonitorUpsideDown  bool
	MonitorConfig      string
	Status             shared.MonitorStatus
	Message            string
	PingMs             int
	StartTime          time.Time
	EndTime            time.Time
	IsUnderMaintenance bool
	TLSInfo            *shared.TLSInfo
	CheckCertExpiry    bool
}

// Judged is the result as the monitor counts it. For an upside-down monitor, a check that passed is
// Down, and one that failed (a Pending one too, as everywhere in the ingest logic) is Up, without a
// response time: nothing answered as it should. The message keeps what the check found and says that
// the monitor is upside down. Maintenance is never turned, nor is a manual monitor's status, which is
// what a person said it is, and any other monitor's result is returned as it is. The result it is called on stays as it was, and calling it on a turned one changes nothing.
func (r *Result) Judged() *Result {
	if !r.MonitorUpsideDown || r.MonitorType == shared.MonitorTypeManual || r.Status == shared.MonitorStatusMaintenance {
		return r
	}
	judged := *r
	judged.MonitorUpsideDown = false
	if r.Status == shared.MonitorStatusUp {
		judged.Status = shared.MonitorStatusDown
	} else {
		judged.Status = shared.MonitorStatusUp
		judged.PingMs = 0
	}
	judged.Message = strings.TrimSpace(r.Message + " (upside down)")
	return &judged
}

// Service turns check results into heartbeats: ADR 0002's "ingest a result". Package ingester's
// NewService stores them. Single mode's checks and pushes, and the cluster API's pushes and probe
// results, call NewInOrderService over NewService. A remote probe's checks go to a Service that
// sends the results to the server.
type Service interface {
	// Ingest stores the result as a heartbeat and publishes the events that follow from it. It
	// reads the previous heartbeat of the monitor on the probe that ran the check to decide
	// Pending and Down, and the state of the monitor's other probes to decide whether the monitor
	// changed status, notify and so on. The results of one probe of a monitor must be stored one
	// at a time, in order; those of different probes of one monitor are ordered by LocationStore.
	Ingest(ctx context.Context, r *Result) error
}
