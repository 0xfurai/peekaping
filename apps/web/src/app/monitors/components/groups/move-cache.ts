import type { MonitorGroupModel, MonitorMonitorResponseDto } from "@/api/types.gen";
import type { Move } from "./drop";

// A move shown before the server answers: what the cached lists and groups become.

type MonitorMove = Extract<Move, { kind: "monitor" }>;
type GroupMove = Extract<Move, { kind: "group" }>;

// Puts `item` before or after its neighbour, or first without one
const insert = <T extends { id: string }>(items: T[], item: T, { beforeId, afterId }: Move): T[] => {
  const at = items.findIndex((other) => other.id === (beforeId ?? afterId));
  const index = at < 0 ? 0 : at + (afterId ? 1 : 0);
  return [...items.slice(0, index), item, ...items.slice(index)];
};

interface MonitorPages {
  pages: { data: MonitorMonitorResponseDto[] | null }[];
}

// The cached pages of the monitors of the group listGroupId ("" for the ungrouped) after the move.
// The same object when the list has nothing to do with it.
export const moveMonitorInList = <T extends MonitorPages>(
  list: T,
  listGroupId: string,
  monitor: MonitorMonitorResponseDto,
  move: MonitorMove
): T => {
  const arrives = listGroupId === move.groupId;
  const holds = list.pages.some((page) => page.data?.some((other) => other.id === move.id));
  if (!arrives && !holds) return list;

  const without = list.pages.map((page) => (page.data ?? []).filter((other) => other.id !== move.id));
  const neighbour = move.beforeId ?? move.afterId;
  // The page that gets it: the neighbour's, or the first
  const target = Math.max(0, without.findIndex((data) => data.some((other) => other.id === neighbour)));
  const moved = { ...monitor, group_id: move.groupId };

  return {
    ...list,
    pages: list.pages.map((page, i) => ({
      ...page,
      data: arrives && i === target ? insert(without[i], moved, move) : without[i],
    })),
  };
};

// The groups, in their order, after the move
export const moveGroup = (groups: MonitorGroupModel[], move: GroupMove): MonitorGroupModel[] => {
  const moved = groups.find((group) => group.id === move.id);
  if (!moved) return groups;
  const others = groups.filter((group) => group.id !== move.id);
  return insert(others, { ...moved, parent_id: move.parentId }, move);
};
