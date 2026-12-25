import { useInfiniteQuery, useQuery } from "@tanstack/react-query";
import { getMonitorGroupsOptions, getMonitorsInfiniteOptions } from "@/api/@tanstack/react-query.gen";

export const PAGE_SIZE = 20;

// The value of GET /monitors' group_id for the monitors that are in no group
export const NO_GROUP = "none";

// Every group of the workspace. Read again each time the list is shown, since a monitor paused,
// moved or deleted on another page changes a group's status and counts.
export const useMonitorGroups = () => useQuery({ ...getMonitorGroupsOptions(), refetchOnMount: "always" });

// The monitors directly in a group, or in none with "", a page at a time
export const useGroupMonitors = (groupId: string) =>
  useInfiniteQuery({
    ...getMonitorsInfiniteOptions({ query: { limit: PAGE_SIZE, group_id: groupId || NO_GROUP } }),
    getNextPageParam: (lastPage, pages) => ((lastPage.data?.length || 0) < PAGE_SIZE ? undefined : pages.length),
    initialPageParam: 0,
  });
