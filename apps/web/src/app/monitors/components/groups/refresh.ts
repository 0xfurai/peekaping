import type { QueryClient } from "@tanstack/react-query";
import {
  getMonitorGroupsQueryKey,
  getMonitorsInfiniteQueryKey,
  getMonitorsQueryKey,
} from "@/api/@tanstack/react-query.gen";

// After a change to groups or to which monitors are in them or run: the groups, every list of
// monitors, and each monitor read on its own, which the edit form would otherwise take stale.
export const refreshAfterGroupChange = (queryClient: QueryClient) => {
  queryClient.removeQueries({
    predicate: (query) => (query.queryKey[0] as { _id?: string })?._id === "getMonitorsById",
  });
  return Promise.all([
    queryClient.invalidateQueries({ queryKey: getMonitorGroupsQueryKey() }),
    queryClient.invalidateQueries({ queryKey: getMonitorsInfiniteQueryKey() }),
    queryClient.invalidateQueries({ queryKey: getMonitorsQueryKey() }),
  ]);
};
