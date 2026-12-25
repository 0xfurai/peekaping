package shared

import "slices"

const (
	// MonitorTypePush is the type of a monitor that waits for pushes to its push URL
	MonitorTypePush = "push"
	// MonitorTypeManual is the type of a monitor whose status a person sets by hand
	MonitorTypeManual = "manual"
)

// ServerTypes are the monitor types that check no target: what they report is known to the server
// alone, from the pushes it got or the status a person set. No probe is dealt a monitor of one of
// them. It is on the local probe, and the server judges it itself, with or without a probe instance.
var ServerTypes = []string{MonitorTypePush, MonitorTypeManual}

// IsServerType reports whether the monitor type is one of ServerTypes
func IsServerType(monitorType string) bool { return slices.Contains(ServerTypes, monitorType) }
