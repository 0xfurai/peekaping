import { useDndContext } from "@dnd-kit/core";
import { useEffect, useRef, type ReactNode } from "react";
import type { MonitorGroupModel } from "@/api/types.gen";

// Holds the list's drop areas, and has them measured again when the list changes during a drag:
// monitors load, or somebody else adds or moves a group. The drag only remeasures an area that
// changes itself, not the ones that it pushes down, and would drop into the group that was under
// the pointer before.
const DropAreas = ({ groups, children }: { groups: MonitorGroupModel[]; children: ReactNode }) => {
  const list = useRef<HTMLDivElement>(null);
  const { active, measureDroppableContainers } = useDndContext();
  const dragging = active !== null;

  // The order can change and leave the height as it was
  useEffect(() => {
    if (dragging) measureDroppableContainers([]);
  }, [dragging, groups, measureDroppableContainers]);

  useEffect(() => {
    if (!dragging || !list.current) return;
    const observer = new ResizeObserver(() => measureDroppableContainers([]));
    observer.observe(list.current);
    return () => observer.disconnect();
  }, [dragging, measureDroppableContainers]);

  return <div ref={list}>{children}</div>;
};

export default DropAreas;
