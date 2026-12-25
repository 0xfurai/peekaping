import type { QueryClient } from "@tanstack/react-query";
import { getMonitorGroupsQueryKey } from "@/api/@tanstack/react-query.gen";
import { createThrottle } from "./throttle";

// The most often the groups are read again because of live results
const REFRESH_INTERVAL_MS = 3000;
const REFRESH_DELAY_MS = 500;

// Reads the groups again a moment after each call, until it is cancelled. A read already on its way
// is waited for and not cancelled, so that slow ones get to finish, and then followed by another,
// since it can miss the change. A read that fails is tried again while the list is shown: the
// heartbeat that asked for it won't come a second time.
export const createGroupRefresh = (queryClient: QueryClient) => {
  const queryKey = getMonitorGroupsQueryKey();
  const groups = () => queryClient.getQueryCache().find({ queryKey });
  let cancels = 0;
  const throttle = createThrottle(
    async () => {
      const cancelsBefore = cancels;
      const underWay = groups()?.state.fetchStatus === "fetching";
      await queryClient.invalidateQueries({ queryKey }, { cancelRefetch: false });
      const query = groups();
      if (cancels !== cancelsBefore || !query?.isActive()) return;
      if (underWay || query.state.status === "error") throttle.call();
    },
    REFRESH_INTERVAL_MS,
    REFRESH_DELAY_MS
  );
  return {
    call: throttle.call,
    cancel: () => {
      cancels++;
      throttle.cancel();
    },
  };
};
