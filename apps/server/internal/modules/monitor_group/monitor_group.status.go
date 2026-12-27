package monitor_group

import (
	"peekaping/internal/modules/monitor"
	"peekaping/internal/modules/shared"
)

// severity ranks the statuses a group can show: the higher, the worse
var severity = map[shared.MonitorStatus]int{
	shared.MonitorStatusUp:          1,
	shared.MonitorStatusMaintenance: 2,
	shared.MonitorStatusPending:     3,
	shared.MonitorStatusDown:        4,
}

// summarize fills in each group's counts and status from the monitors in it and in the groups
// inside it. A group shows the worst status among those that run: a monitor that is paused, of a
// type that is off or past the workspace's limit doesn't count, and a group with none that runs
// has no status.
func summarize(groups []*Model, members []*monitor.Model) {
	byID := make(map[string]*Model, len(groups))
	for _, g := range groups {
		byID[g.ID] = g
	}
	for _, m := range members {
		// The walk up visits no more groups than there are, whatever is stored
		group := byID[m.GroupID]
		for range groups {
			if group == nil {
				break
			}
			group.add(m)
			group = byID[group.ParentID]
		}
	}
}

// add counts a monitor in the group
func (g *Model) add(m *monitor.Model) {
	g.MonitorCount++
	if !m.Active || m.TypeDisabled || m.OverLimit {
		return
	}
	g.RunningMonitorCount++
	if status := m.Status; g.Status == nil || severity[status] > severity[*g.Status] {
		g.Status = &status
	}
}
