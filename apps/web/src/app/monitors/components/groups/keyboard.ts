import { pointerWithin, type CollisionDetection, type KeyboardCoordinateGetter } from "@dnd-kit/core";
import type { MutableRefObject } from "react";
import type { MonitorGroupModel } from "@/api/types.gen";
import { resolveDrop, type DragItem, type DropTarget } from "./drop";

// The drop area the keyboard has moved to, or null while it hasn't left where it started
export type KeyboardTarget = MutableRefObject<string | number | null>;

// Where the pointer of a mouse or touch drag is, or null for a keyboard drag
export type Pointer = MutableRefObject<{ x: number; y: number } | null>;

// What a drag is over. With a pointer it is the smallest area under it, so a card wins over the
// area around it. With the keyboard there is no pointer: it is the area the arrow keys chose.
export const collisionDetectionFor =
  (target: KeyboardTarget, pointer: Pointer): CollisionDetection =>
  (args) => {
    pointer.current = args.pointerCoordinates;
    if (!args.pointerCoordinates) return [{ id: target.current ?? args.active.id }];
    const area = (id: string | number) => {
      const rect = args.droppableRects.get(id);
      return rect ? rect.width * rect.height : 0;
    };
    return pointerWithin(args).sort((a, b) => area(a.id) - area(b.id));
  };

// The up and down arrows step through the places a drop can go, from the top of the list down
export const coordinateGetterFor =
  (target: KeyboardTarget, groups: () => MonitorGroupModel[]): KeyboardCoordinateGetter =>
  (event, { context }) => {
    const step = event.code === "ArrowDown" ? 1 : event.code === "ArrowUp" ? -1 : 0;
    const { active, droppableContainers, droppableRects } = context;
    const item = active?.data.current as DragItem | undefined;
    if (!step || !active || !item) return undefined;
    event.preventDefault();

    const places = droppableContainers
      .getEnabled()
      .filter((area) => droppableRects.has(area.id))
      .filter(
        (area) =>
          area.id === active.id ||
          (area.data.current && resolveDrop(item, area.data.current as DropTarget, groups(), false))
      )
      .map((area) => ({ id: area.id, rect: droppableRects.get(area.id)! }))
      .sort((a, b) => a.rect.top - b.rect.top || a.rect.left - b.rect.left);
    const at = places.findIndex((place) => place.id === (target.current ?? active.id));
    const next = places[at + step];
    if (!next) return undefined;
    target.current = next.id;
    return { x: next.rect.left, y: next.rect.top };
  };
