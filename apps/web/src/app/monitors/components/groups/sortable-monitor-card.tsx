import { useSortable } from "@dnd-kit/sortable";
import type { MonitorMonitorResponseDto } from "@/api";
import { cn } from "@/lib/utils";
import MonitorCard from "../monitor-card";
import DragHandle from "./drag-handle";
import { dropSide, useDragState } from "./drag-state";
import type { DragItem } from "./drop";
import DropLine from "./drop-line";
import { useGroupList } from "./group-list-context";

interface SortableMonitorCardProps {
  monitor: MonitorMonitorResponseDto;
  // Its place among the cards of its group, or among the ungrouped ones
  index: number;
  probes?: { id: string; name: string }[];
  unsupportedProbeIds?: string[];
}

// The data a dragged or dropped-on card carries
export type MonitorDragData = Extract<DragItem, { kind: "monitor" }> & { monitor: MonitorMonitorResponseDto };

const SortableMonitorCard = ({ monitor, index, ...probes }: SortableMonitorCardProps) => {
  const { editing } = useGroupList();
  const data: MonitorDragData = {
    kind: "monitor",
    id: monitor.id,
    groupId: monitor.group_id ?? "",
    index,
    name: monitor.name,
    monitor,
  };
  const { attributes, listeners, setNodeRef, setActivatorNodeRef, isDragging } = useSortable({
    id: `monitor:${monitor.id}`,
    data,
    disabled: !editing,
  });
  const drag = useDragState();

  return (
    // flow-root keeps the card's margin inside, so that there is no gap between two drop areas
    <div ref={setNodeRef} className={cn("relative flow-root", isDragging && "opacity-40")}>
      <DropLine side={dropSide(drag, "monitor", monitor.id)} />
      <MonitorCard
        monitor={monitor}
        {...probes}
        dragHandle={
          editing && (
            <DragHandle
              name={monitor.name}
              attributes={attributes}
              listeners={listeners}
              setActivatorNodeRef={setActivatorNodeRef}
            />
          )
        }
      />
    </div>
  );
};

export default SortableMonitorCard;
