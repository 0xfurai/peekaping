import type { QueryClient } from "@tanstack/react-query";
import { getMonitorGroupsQueryKey } from "@/api/@tanstack/react-query.gen";
import { createThrottle } from "./throttle";

// The most often the groups are read again because of live results
const REFRESH_INTERVAL_MS = 3000;
const REFRESH_DELAY_MS = 500;

// Reads the groups again a moment after each call. A read that fails is tried again while the list
// is shown: the heartbeat that asked for it won't come a second time.
export const createGroupRefresh = (queryClient: QueryClient) => {
  const queryKey = getMonitorGroupsQueryKey();
  const throttle = createThrottle(
    async () => {
      await queryClient.invalidateQueries({ queryKey });
      const query = queryClient.getQueryCache().find({ queryKey });
      if (query?.state.status === "error" && query.isActive()) throttle.call();
    },
    REFRESH_INTERVAL_MS,
    REFRESH_DELAY_MS
  );
  return throttle;
};
