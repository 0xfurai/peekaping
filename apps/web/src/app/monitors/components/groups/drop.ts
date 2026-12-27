import type { MonitorGroupModel } from "@/api/types.gen";
import { subtreeIds } from "./tree";

// Where a drop goes: what is dragged and what it is over, turned into the move to ask the API for.

export type DragItem =
  // index is the card's place among those of its group, or among the ungrouped ones
  | { kind: "monitor"; id: string; groupId: string; index: number; name: string }
  | { kind: "group"; id: string; name: string };

export type DropTarget =
  | Extract<DragItem, { kind: "monitor" }>
  // A group's header
  | { kind: "group"; id: string }
  // A group's "move inside", or the placeholder of an empty group
  | { kind: "into"; id: string }
  | { kind: "ungrouped" };

export type Move =
  // groupId "" is no group
  | { kind: "monitor"; id: string; groupId: string; beforeId?: string; afterId?: string }
  // parentId "" is the top level
  | { kind: "group"; id: string; parentId: string; beforeId?: string; afterId?: string };

type MonitorItem = Extract<DragItem, { kind: "monitor" }>;
type GroupItem = Extract<DragItem, { kind: "group" }>;

// A monitor goes next to a monitor, or first into a group, or first among the ungrouped ones.
// Among its own group's cards, the direction of the drag says which side of the target; elsewhere
// `below` does: whether it is over the target's lower half.
const dropMonitor = (item: MonitorItem, target: DropTarget, below: boolean): Move | null => {
  const move = { kind: "monitor", id: item.id } as const;
  if (target.kind === "monitor") {
    if (target.id === item.id) return null;
    const after = target.groupId === item.groupId ? item.index < target.index : below;
    return { ...move, groupId: target.groupId, [after ? "afterId" : "beforeId"]: target.id };
  }
  const groupId = target.kind === "ungrouped" ? "" : target.id;
  return groupId === item.groupId ? null : { ...move, groupId };
};

// To the end of the top level, when it isn't there already
const toTopLevel = (item: GroupItem, groups: MonitorGroupModel[]): Move | null => {
  const top = groups.filter((group) => !group.parent_id);
  if (top.at(-1)?.id === item.id) return null;
  const last = top.filter((group) => group.id !== item.id).at(-1);
  return { kind: "group", id: item.id, parentId: "", afterId: last?.id };
};

// A group goes next to another group (in that one's parent), into one, or back to the top level.
// Never into itself or a group inside it.
const dropGroup = (
  item: GroupItem,
  target: DropTarget,
  groups: MonitorGroupModel[],
  below: boolean
): Move | null => {
  if (target.kind === "ungrouped") return toTopLevel(item, groups);
  if (target.kind === "monitor") return target.groupId ? null : toTopLevel(item, groups);
  if (subtreeIds(groups, item.id).has(target.id)) return null;

  const dragged = groups.find((group) => group.id === item.id);
  const over = groups.find((group) => group.id === target.id);
  if (!dragged || !over) return null;
  const move = { kind: "group", id: item.id } as const;
  if (target.kind === "into") {
    return over.id === dragged.parent_id ? null : { ...move, parentId: over.id };
  }
  // The list is in the groups' order, so among siblings the direction of the drag says which side
  const after = over.parent_id === dragged.parent_id ? groups.indexOf(dragged) < groups.indexOf(over) : below;
  return { ...move, parentId: over.parent_id, [after ? "afterId" : "beforeId"]: over.id };
};

export const resolveDrop = (
  item: DragItem,
  target: DropTarget,
  groups: MonitorGroupModel[],
  below: boolean
): Move | null =>
  item.kind === "monitor" ? dropMonitor(item, target, below) : dropGroup(item, target, groups, below);
