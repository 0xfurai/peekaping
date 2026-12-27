package monitor

import (
	"context"
	"errors"
	"fmt"

	"peekaping/internal/modules/shared"
	"peekaping/internal/modules/workspace"
	"peekaping/internal/utils"
)

// MoveDto says where a monitor goes: into a group, or out of one, and next to which monitor there
type MoveDto struct {
	GroupID  *string `json:"group_id" validate:"required" nullable:"false" doc:"The monitor group to put the monitor in, empty for none"`
	BeforeID string  `json:"before_id,omitempty" doc:"Put the monitor directly before this one, a monitor of the same group. Without before_id and after_id it goes first."`
	AfterID  string  `json:"after_id,omitempty" doc:"Put the monitor directly after this one, a monitor of the same group"`
}

// Move puts the monitor in the group, next to the neighbour the request names, and numbers the
// group's monitors from 1. It is not a save of any of them: their updated_at stays, and nothing is
// published.
func (mr *MonitorServiceImpl) Move(ctx context.Context, workspaceID workspace.ID, id string, move *MoveDto) (*Model, error) {
	groupID := utils.LowerUUID(groupNamed(move.GroupID))
	var moved *Model
	err := mr.transactor.WithTx(ctx, func(ctx context.Context) error {
		// The workspace is held, so that two moves number the monitors one after the other
		if err := mr.holdForGroup(ctx, workspaceID, &groupID); err != nil {
			return err
		}
		current, err := mr.findInWorkspace(ctx, workspaceID, id)
		if err != nil {
			return err
		}
		if err := mr.requireGroup(ctx, workspaceID, &groupID); err != nil {
			return err
		}
		if err := mr.placeMoved(ctx, workspaceID, current, groupID, move); err != nil {
			return err
		}
		moved, err = mr.findInWorkspace(ctx, workspaceID, id)
		return err
	})
	return moved, err
}

// placeMoved writes the places that the move changes, in the caller's transaction
func (mr *MonitorServiceImpl) placeMoved(ctx context.Context, workspaceID workspace.ID, current *Model, groupID string, move *MoveDto) error {
	siblings, err := mr.monitorRepository.FindPlaced(ctx, workspaceID, groupID)
	if err != nil {
		return fmt.Errorf("read the group's monitors: %w", err)
	}
	from := shared.Placed{ID: current.ID, Container: current.GroupID, Position: current.Position}
	places, err := shared.Move(siblings, from, groupID, utils.LowerUUID(move.BeforeID), utils.LowerUUID(move.AfterID))
	if err != nil {
		return err
	}
	for _, placed := range places {
		err := mr.monitorRepository.Place(ctx, workspaceID, placed)
		// Another monitor of the group that was deleted since it was read needs no place
		if err != nil && (placed.ID == current.ID || !errors.Is(err, ErrMonitorNotFound)) {
			return err
		}
	}
	return nil
}
