import { createContext, useContext } from "react";
import type { MonitorGroupModel } from "@/api/types.gen";
import type { GroupActions } from "./group-menu";

// What every group of the list reads, whatever its depth
export interface GroupList {
  groups: MonitorGroupModel[];
  // Whether the groups are being edited. Until then the list only opens and closes them.
  editing: boolean;
  collapsed: Set<string>;
  toggle: (groupId: string) => void;
  actions: GroupActions;
}

export const GroupListContext = createContext<GroupList | null>(null);

export const useGroupList = (): GroupList => {
  const list = useContext(GroupListContext);
  if (!list) throw new Error("useGroupList must be used inside the grouped monitor list");
  return list;
};
