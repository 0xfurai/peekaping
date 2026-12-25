import { useQueryClient } from "@tanstack/react-query";
import { useEffect, useMemo } from "react";
import type { HeartbeatModel } from "@/api";
import { useWorkspaceHeartbeats } from "@/context/websocket-context";
import { createGroupRefresh } from "./group-refresh";
import { createStatusChanges } from "./status-changes";

// Keeps the groups' status current: a monitor that changes status can change its groups' status,
// which only the server works out.
export const useLiveGroupStatus = () => {
  const queryClient = useQueryClient();
  const refresh = useMemo(() => createGroupRefresh(queryClient), [queryClient]);
  useEffect(() => refresh.cancel, [refresh]);
  const changed = useMemo(() => createStatusChanges(), []);
  useWorkspaceHeartbeats((heartbeat: HeartbeatModel) => {
    if (changed(heartbeat)) refresh.call();
  });
};
