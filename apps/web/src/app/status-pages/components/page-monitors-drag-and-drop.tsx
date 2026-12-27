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
import DragPreview from "@/app/monitors/components/groups/drag-preview";
import { collisionDetectionFor, coordinateGetterFor } from "@/app/monitors/components/groups/keyboard";
import { useDragSensors } from "@/app/monitors/components/groups/sensors";
import { useLocalizedTranslation } from "@/hooks/useTranslation";
import { DropStateContext } from "./drop-state";
import {
  OUTSIDE,
  containerOf,
  moveMonitor,
  resolveDrop,
  type Drop,
  type DropPlace,
  type PageLayout,
} from "./section-layout";

// The data a dragged monitor carries, and the data of the places it can be dropped on. The name of
// a row is its monitor's, and that of a list's end is its section's.
export interface DraggedMonitor {
  id: string;
  name: string;
}
export type NamedDropPlace = DropPlace & { name: string };

// Monitors move by mouse, touch or keyboard, within a list and between the lists of the page
const PageMonitorsDragAndDrop = ({
  layout,
  onMove,
  children,
}: {
  layout: PageLayout;
  onMove: (layout: PageLayout) => void;
  children: ReactNode;
}) => {
  const { t } = useLocalizedTranslation();
  const [active, setActive] = useState<DraggedMonitor | null>(null);
  const [drop, setDrop] = useState<{ place: DropPlace; side: Drop["side"] } | null>(null);
  const keyboardTarget = useRef<string | number | null>(null);
  // Whether the drag has been over anything but where it started
  const left = useRef(false);
  const pointer = useRef<{ x: number; y: number } | null>(null);
  const latest = useRef(layout);
  latest.current = layout;

  const sensors = useDragSensors(
    coordinateGetterFor(
      keyboardTarget,
      (item: DraggedMonitor, place: NamedDropPlace) => resolveDrop(latest.current, item.id, place, undefined) !== null
    )
  );

  const read = (dragged: Active, over: Over | null) => {
    const item = dragged.data.current as DraggedMonitor;
    const place = (over?.data.current ?? null) as NamedDropPlace | null;
    // Which half of the target is the pointer on? A keyboard drag has no pointer.
    const below = pointer.current && over ? pointer.current.y > over.rect.top + over.rect.height / 2 : undefined;
    return { item, place, to: place ? resolveDrop(latest.current, item.id, place, below) : null };
  };

  const announce = ({ active: dragged, over }: { active: Active; over: Over | null }) => {
    // Picking up is over itself at once, and would cut off "picked up"
    left.current ||= over?.id !== dragged.id;
    if (!left.current) return undefined;
    const { item, place, to } = read(dragged, over);
    const name = item.name;
    if (!place || !to) return t("monitor_groups.drag_no_change", { name });
    if (place.kind === "row") {
      const key = to.side === "before" ? "monitor_groups.drag_before" : "monitor_groups.drag_after";
      return t(key, { name, target: place.name });
    }
    if (to.key === containerOf(latest.current, item.id)) {
      const list = moveMonitor(latest.current, item.id, to.key, to.index);
      const monitors = to.key === OUTSIDE ? list.monitors : list.sections.find((s) => s.key === to.key)!.monitors;
      return t("monitor_groups.drag_after", { name, target: monitors[to.index - 1].label });
    }
    return to.key === OUTSIDE
      ? t("status_pages.sections.drag_outside", { name })
      : t("monitor_groups.drag_into", { name, target: place.name });
  };

  const follow = ({ active: dragged, over }: DragMoveEvent) => {
    const { place, to } = read(dragged, over);
    const next = place && to ? { place, side: to.side } : null;
    setDrop((current) => (JSON.stringify(current) === JSON.stringify(next) ? current : next));
  };

  const finish = () => {
    setActive(null);
    setDrop(null);
    keyboardTarget.current = null;
  };

  const end = ({ active: dragged, over }: DragEndEvent) => {
    const { item, to } = read(dragged, over);
    if (to) onMove(moveMonitor(latest.current, item.id, to.key, to.index));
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
            t("monitor_groups.drag_picked_up", { name: (dragged.data.current as DraggedMonitor).name }),
          onDragOver: announce,
          onDragEnd: announce,
          onDragCancel: ({ active: dragged }) =>
            t("monitor_groups.drag_cancelled", { name: (dragged.data.current as DraggedMonitor).name }),
        },
      }}
      onDragStart={({ active: dragged }) => {
        keyboardTarget.current = null;
        left.current = false;
        setActive(dragged.data.current as DraggedMonitor);
      }}
      onDragMove={follow}
      onDragOver={follow}
      onDragEnd={end}
      onDragCancel={finish}
    >
      <DropStateContext.Provider value={drop}>{children}</DropStateContext.Provider>
      <DragOverlay dropAnimation={null}>{active && <DragPreview name={active.name} />}</DragOverlay>
    </DndContext>
  );
};

export default PageMonitorsDragAndDrop;
