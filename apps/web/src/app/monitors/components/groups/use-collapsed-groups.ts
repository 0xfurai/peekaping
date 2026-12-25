import { useCallback, useState } from "react";
import { readCollapsed, writeCollapsed } from "./open-state";

// The closed groups of a workspace. Mount it again for another workspace (a key on the component).
export const useCollapsedGroups = (workspaceId: string) => {
  const [collapsed, setCollapsed] = useState(() => readCollapsed(workspaceId));

  const toggle = useCallback(
    (groupId: string) =>
      setCollapsed((current) => {
        const next = new Set(current);
        if (!next.delete(groupId)) next.add(groupId);
        writeCollapsed(workspaceId, next);
        return next;
      }),
    [workspaceId]
  );

  return { collapsed, toggle };
};
