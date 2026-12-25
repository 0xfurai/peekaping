package monitor_group

import (
	"context"
	"errors"
	"slices"
	"strings"

	"peekaping/internal/modules/monitor"
	"peekaping/internal/modules/workspace"
)

// SetActive pauses or resumes every monitor in the group and the groups inside it, all of them or
// none: a resume that would pass the workspace's limit of active monitors is refused and changes
// nothing (limits.ReachedError). A monitor that is in that state already is left alone. The changes
// are published once they are committed.
func (s *ServiceImpl) SetActive(ctx context.Context, workspaceID workspace.ID, id string, active bool) (*Model, error) {
	var changed []*monitor.Model
	err := s.held(ctx, workspaceID, func(ctx context.Context, groups []*Model) error {
		group, err := require(groups, id)
		if err != nil {
			return err
		}
		ids, err := s.toSwitch(ctx, workspaceID, groups, group.ID, active)
		if err != nil {
			return err
		}
		changed, err = s.switchMonitors(ctx, workspaceID, ids, active)
		return err
	})
	if err != nil {
		return nil, err
	}
	s.monitorService.PublishUpdated(ctx, changed)
	return s.FindByID(ctx, workspaceID, id)
}

// toSwitch are the monitors inside the group whose active setting is not the one asked for, in id
// order
func (s *ServiceImpl) toSwitch(ctx context.Context, workspaceID workspace.ID, groups []*Model, groupID string, active bool) ([]string, error) {
	members, err := s.monitors.FindGroupMembers(ctx, workspaceID)
	if err != nil {
		return nil, err
	}
	within := groupsWithin(groups, groupID)
	members = slices.DeleteFunc(members, func(m *monitor.Model) bool {
		return m.Active == active || !within[m.GroupID]
	})
	slices.SortFunc(members, func(a, b *monitor.Model) int { return strings.Compare(a.ID, b.ID) })
	ids := make([]string, len(members))
	for i, m := range members {
		ids[i] = m.ID
	}
	return ids, nil
}

// switchMonitors sets the active setting of each monitor as a partial update of it does, limits and
// all, publishing nothing, and returns them as they are stored now
func (s *ServiceImpl) switchMonitors(ctx context.Context, workspaceID workspace.ID, ids []string, active bool) ([]*monitor.Model, error) {
	var changed []*monitor.Model
	for _, id := range ids {
		updated, err := s.monitorService.UpdatePartial(ctx, workspaceID, id, &monitor.PartialUpdateDto{Active: &active}, true)
		if errors.Is(err, monitor.ErrMonitorNotFound) {
			continue // deleted meanwhile
		}
		if err != nil {
			return nil, err
		}
		changed = append(changed, updated)
	}
	return changed, nil
}

// groupsWithin are the IDs of the group and of every group inside it
func groupsWithin(groups []*Model, groupID string) map[string]bool {
	children := map[string][]string{}
	for _, g := range groups {
		children[g.ParentID] = append(children[g.ParentID], g.ID)
	}
	within := map[string]bool{groupID: true}
	queue := []string{groupID}
	for i := 0; i < len(queue); i++ {
		for _, child := range children[queue[i]] {
			if !within[child] {
				within[child] = true
				queue = append(queue, child)
			}
		}
	}
	return within
}
