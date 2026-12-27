import type { MonitorGroupModel } from "@/api/types.gen";
import type { DragItem, DropTarget, Move } from "./drop";

type Translate = (key: string, vars?: Record<string, unknown>) => string;

// What a screen reader is told about the place the dragged one is over: the same move the drop
// would make
export const announceDrop = (
  t: Translate,
  item: DragItem,
  target: DropTarget | null,
  move: Move | null,
  groups: MonitorGroupModel[]
): string => {
  const { name } = item;
  if (!target || !move) return t("monitor_groups.drag_no_change", { name });
  const groupName = (id: string) => groups.find((group) => group.id === id)?.name;

  if (target.kind === "into" || (target.kind === "group" && item.kind === "monitor")) {
    return t("monitor_groups.drag_into", { name, target: groupName(target.id) });
  }
  if (target.kind === "ungrouped") {
    return item.kind === "monitor"
      ? t("monitor_groups.drag_ungroup", { name })
      : t("monitor_groups.drag_top_level", { name });
  }
  // A group over an ungrouped monitor
  if (item.kind === "group" && target.kind === "monitor") return t("monitor_groups.drag_top_level", { name });

  const neighbour = target.kind === "monitor" ? target.name : groupName(target.id);
  return move.beforeId
    ? t("monitor_groups.drag_before", { name, target: neighbour })
    : t("monitor_groups.drag_after", { name, target: neighbour });
};
