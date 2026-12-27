import {
  DndContext,
  DragOverlay,
  MeasuringStrategy,
  type Active,
  type DragEndEvent,
  type DragMoveEvent,
  type Over,
} from "@dnd-kit/core";
import { useRef, useState, type ReactNode } from "react";
import type { MonitorGroupModel } from "@/api/types.gen";
import { useLocalizedTranslation } from "@/hooks/useTranslation";
import { announceDrop } from "./announce";
import DragPreview from "./drag-preview";
import { DragStateContext } from "./drag-state";
import DropAreas from "./drop-areas";
import { resolveDrop, type DragItem, type DropTarget, type Move } from "./drop";
import { collisionDetectionFor, coordinateGetterFor } from "./keyboard";
import { useDragSensors } from "./sensors";
import type { MonitorDragData } from "./sortable-monitor-card";
import { useMove } from "./use-move";

// One drag and drop context for the whole grouped list: monitors and groups move by mouse, touch
// or keyboard, between and into groups.
const MonitorDragAndDrop = ({ groups, children }: { groups: MonitorGroupModel[]; children: ReactNode }) => {
  const { t } = useLocalizedTranslation();
  const [active, setActive] = useState<DragItem | null>(null);
  const [move, setMove] = useState<Move | null>(null);
  const { mutate } = useMove();
  const keyboardTarget = useRef<string | number | null>(null);
  // Whether the drag has been over anything but where it started
  const left = useRef(false);
  const pointer = useRef<{ x: number; y: number } | null>(null);
  const latestGroups = useRef(groups);
  latestGroups.current = groups;

  const sensors = useDragSensors(
    coordinateGetterFor(
      keyboardTarget,
      (item: DragItem, over: DropTarget) => resolveDrop(item, over, latestGroups.current, false) !== null
    )
  );

  const read = (dragged: Active, over: Over | null) => {
    const item = dragged.data.current as DragItem;
    const target = (over?.data.current ?? null) as DropTarget | null;
    // Is the pointer over the target's lower half? A keyboard drag has no pointer: before it.
    const below = !!pointer.current && !!over && pointer.current.y > over.rect.top + over.rect.height / 2;
    return { item, target, move: target ? resolveDrop(item, target, latestGroups.current, below) : null };
  };

  const announce = ({ active: dragged, over }: { active: Active; over: Over | null }) => {
    // Picking up is over itself at once, and would cut off "picked up"
    left.current ||= over?.id !== dragged.id;
    if (!left.current) return undefined;
    const { item, target, move: next } = read(dragged, over);
    return announceDrop(t, item, target, next, latestGroups.current);
  };

  const follow = ({ active: dragged, over }: DragMoveEvent) => {
    const next = read(dragged, over).move;
    setMove((current) => (JSON.stringify(current) === JSON.stringify(next) ? current : next));
  };

  const finish = () => {
    setActive(null);
    setMove(null);
    keyboardTarget.current = null;
  };

  const drop = ({ active: dragged, over }: DragEndEvent) => {
    const next = read(dragged, over).move;
    if (next) mutate({ move: next, monitor: (dragged.data.current as Partial<MonitorDragData>).monitor });
    finish();
  };

  return (
    <DndContext
      sensors={sensors}
      collisionDetection={collisionDetectionFor(keyboardTarget, pointer)}
      measuring={{ droppable: { strategy: MeasuringStrategy.Always } }}
      accessibility={{
        screenReaderInstructions: { draggable: t("monitor_groups.drag_instructions") },
        announcements: {
          onDragStart: ({ active: dragged }) =>
            t("monitor_groups.drag_picked_up", { name: (dragged.data.current as DragItem).name }),
          onDragOver: announce,
          onDragEnd: announce,
          onDragCancel: ({ active: dragged }) =>
            t("monitor_groups.drag_cancelled", { name: (dragged.data.current as DragItem).name }),
        },
      }}
      onDragStart={({ active: dragged }) => {
        keyboardTarget.current = null;
        left.current = false;
        setActive(dragged.data.current as DragItem);
      }}
      onDragMove={follow}
      onDragOver={follow}
      onDragEnd={drop}
      onDragCancel={finish}
    >
      <DragStateContext.Provider value={{ active, move }}>
        <DropAreas groups={groups}>{children}</DropAreas>
      </DragStateContext.Provider>
      <DragOverlay dropAnimation={null}>
        {active && <DragPreview name={active.name} />}
      </DragOverlay>
    </DndContext>
  );
};

export default MonitorDragAndDrop;
