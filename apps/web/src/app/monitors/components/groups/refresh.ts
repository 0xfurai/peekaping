import type { Query, QueryClient } from "@tanstack/react-query";
import {
  getMonitorGroupsQueryKey,
  getMonitorsInfiniteQueryKey,
  getMonitorsQueryKey,
} from "@/api/@tanstack/react-query.gen";

// After a change to groups or to which monitors are in them or run: the groups, every list of
// monitors, and each monitor read on its own, which the edit form would otherwise take stale. One
// that is on the page is read again in place, since removing it would leave the page with the old one.
export const refreshAfterGroupChange = (queryClient: QueryClient) => {
  const oneMonitor = (query: Query) => (query.queryKey[0] as { _id?: string })?._id === "getMonitorsById";
  queryClient.removeQueries({ type: "inactive", predicate: oneMonitor });
  return Promise.all([
    queryClient.invalidateQueries({ predicate: oneMonitor }),
    queryClient.invalidateQueries({ queryKey: getMonitorGroupsQueryKey() }),
    queryClient.invalidateQueries({ queryKey: getMonitorsInfiniteQueryKey() }),
    queryClient.invalidateQueries({ queryKey: getMonitorsQueryKey() }),
  ]);
};
