import { useDroppable } from "@dnd-kit/core";
import { useSortable } from "@dnd-kit/sortable";
import { ChevronDown, ChevronRight, CornerDownRight } from "lucide-react";
import type { MonitorGroupModel } from "@/api/types.gen";
import { useLocalizedTranslation } from "@/hooks/useTranslation";
import { cn } from "@/lib/utils";
import DragHandle from "./drag-handle";
import { dropsInto, useDragState } from "./drag-state";
import { resolveDrop, type DragItem, type DropTarget } from "./drop";
import { useGroupList } from "./group-list-context";
import GroupMenuButton from "./group-menu-button";
import GroupStatus from "./group-status";

// Shown on a header while a group is dragged: a drop here nests it, one on the header reorders
const MoveInside = ({ groupId }: { groupId: string }) => {
  const { t } = useLocalizedTranslation();
  const data: DropTarget = { kind: "into", id: groupId };
  const { setNodeRef } = useDroppable({ id: `into:${groupId}`, data });
  const drag = useDragState();
  return (
    <span
      ref={setNodeRef}
      data-testid="move-inside"
      className={cn(
        "flex h-8 shrink-0 items-center gap-1 rounded-md border border-dashed px-2 text-xs",
        dropsInto(drag, groupId) && "border-primary bg-primary text-primary-foreground"
      )}
    >
      <CornerDownRight className="h-3 w-3" aria-hidden />
      {/* The icon alone on a narrow screen, so that the headers don't grow as a drag starts */}
      <span className="sr-only sm:not-sr-only">{t("monitor_groups.move_inside")}</span>
    </span>
  );
};

interface GroupHeaderProps {
  group: MonitorGroupModel;
  open: boolean;
  bodyId: string;
  onToggle: () => void;
}

const GroupHeader = ({ group, open, bodyId, onToggle }: GroupHeaderProps) => {
  const { t } = useLocalizedTranslation();
  const { groups, editing } = useGroupList();
  const data: DragItem & DropTarget = { kind: "group", id: group.id, name: group.name };
  const { attributes, listeners, setNodeRef, setActivatorNodeRef, isDragging } = useSortable({
    id: `group:${group.id}`,
    data,
    disabled: !editing,
  });
  const drag = useDragState();
  const Chevron = open ? ChevronDown : ChevronRight;
  // Every monitor running is what one expects, and no monitor running is what the status says
  const someStopped = group.running_monitor_count > 0 && group.running_monitor_count < group.monitor_count;
  // Only while a group is dragged that can go into this one: not itself, one inside it or its parent
  const canTake =
    drag.active?.kind === "group" && !!resolveDrop(drag.active, { kind: "into", id: group.id }, groups, false);

  return (
    <div
      ref={setNodeRef}
      data-testid="monitor-group-header"
      className={cn(
        "flex min-h-11 items-center gap-1 rounded-xl px-4 sm:gap-2",
        editing && "bg-muted/50",
        isDragging && "opacity-40",
        drag.active?.kind === "monitor" && dropsInto(drag, group.id) && "ring-2 ring-inset ring-primary"
      )}
    >
      {editing && (
        <DragHandle
          name={group.name}
          attributes={attributes}
          listeners={listeners}
          setActivatorNodeRef={setActivatorNodeRef}
        />
      )}
      <button
        type="button"
        className="flex min-w-0 flex-1 cursor-pointer items-center gap-2 rounded-md py-1 text-left"
        aria-expanded={open}
        aria-controls={open ? bodyId : undefined}
        onClick={onToggle}
      >
        <Chevron className="size-4 shrink-0 text-muted-foreground" aria-hidden />
        {/* On a narrow screen the status goes under the name, which keeps the whole line */}
        <span className="flex min-w-0 flex-1 flex-col sm:flex-row sm:items-center sm:gap-3">
          <span className="min-w-0 truncate text-sm font-semibold sm:flex-1">{group.name}</span>
          <span className="flex flex-wrap items-center gap-x-3 text-sm">
            <GroupStatus status={group.status} />
            {someStopped && (
              <span className="text-muted-foreground">
                {t("monitor_groups.running_count", {
                  running: group.running_monitor_count,
                  total: group.monitor_count,
                })}
              </span>
            )}
          </span>
        </span>
      </button>
      {canTake && <MoveInside groupId={group.id} />}
      {editing && <GroupMenuButton group={group} />}
    </div>
  );
};

export default GroupHeader;
