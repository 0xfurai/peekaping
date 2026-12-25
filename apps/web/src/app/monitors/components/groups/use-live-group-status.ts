import { useQueryClient } from "@tanstack/react-query";
import { useEffect, useMemo } from "react";
import type { HeartbeatModel } from "@/api";
import { getMonitorGroupsQueryKey } from "@/api/@tanstack/react-query.gen";
import { useWorkspaceHeartbeats } from "@/context/websocket-context";
import { createStatusChanges } from "./status-changes";
import { createThrottle } from "./throttle";

// The most often the groups are read again because of live results
const REFRESH_INTERVAL_MS = 3000;
const REFRESH_DELAY_MS = 500;

// Keeps the groups' status current: a monitor that changes status can change its groups' status,
// which only the server works out.
export const useLiveGroupStatus = () => {
  const queryClient = useQueryClient();
  const throttle = useMemo(
    () =>
      createThrottle(
        () => queryClient.invalidateQueries({ queryKey: getMonitorGroupsQueryKey() }),
        REFRESH_INTERVAL_MS,
        REFRESH_DELAY_MS
      ),
    [queryClient]
  );
  useEffect(() => throttle.cancel, [throttle]);
  const changed = useMemo(() => createStatusChanges(), []);
  useWorkspaceHeartbeats((heartbeat: HeartbeatModel) => {
    if (changed(heartbeat)) throttle.call();
  });
};
