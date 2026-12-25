import { createContext, useContext } from "react";
import type { DragItem, Move } from "./drop";

// The drag under way: what is dragged, and the move a drop here would make
export interface DragState {
  active: DragItem | null;
  move: Move | null;
}

export const DragStateContext = createContext<DragState>({ active: null, move: null });

export const useDragState = () => useContext(DragStateContext);

// Whether a drop now would put the dragged one in the group ("" is the ungrouped area or the top
// level) without a neighbour
export const dropsInto = ({ move }: DragState, groupId: string): boolean => {
  if (!move || move.beforeId || move.afterId) return false;
  return (move.kind === "monitor" ? move.groupId : move.parentId) === groupId;
};

// Which side of the monitor or group the dragged one would go, if it goes next to it
export const dropSide = ({ move }: DragState, kind: Move["kind"], id: string): "before" | "after" | undefined => {
  if (move?.kind !== kind) return undefined;
  if (move.beforeId === id) return "before";
  return move.afterId === id ? "after" : undefined;
};
