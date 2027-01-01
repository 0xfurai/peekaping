import {
  focusManager,
  replaceEqualDeep,
  type InfiniteData,
} from "@tanstack/react-query";
import type { GetMonitorsResponse } from "@/api";
import { hasLocations } from "./locations";

type MonitorList = InfiniteData<GetMonitorsResponse>;

export const needsLocationPoll = (list?: MonitorList) =>
  list?.pages.some((page) =>
    page.data?.some((monitor) => hasLocations(monitor.locations))
  ) ?? false;

export function startLocationPoll(
  refetch: (options: { cancelRefetch: false }) => void
) {
  const timer = setInterval(() => {
    if (focusManager.isFocused()) refetch({ cancelRefetch: false });
  }, 30_000);
  return () => clearInterval(timer);
}

// Infinite queries fetch pages sequentially. A socket update can land after
// one page returns but before the entire list is committed to the cache.
function locationsByMonitor(list: MonitorList) {
  return new Map(
    list.pages.flatMap((page) =>
      (page.data ?? []).map(
        (monitor) => [monitor.id, monitor.locations] as const
      )
    )
  );
}

const requestStarts = new WeakMap<GetMonitorsResponse, MonitorList>();

export function fetchedMonitorPage(
  page: GetMonitorsResponse,
  atStart?: MonitorList
) {
  if (atStart) requestStarts.set(page, atStart);
  return page;
}

export function reconcileLocations(previous: unknown, incoming: unknown) {
  const cached = previous as MonitorList | undefined;
  const next = incoming as MonitorList;
  if (!cached) return next;
  const locations = locationsByMonitor(cached);
  const hasFetchedPage = next.pages.some((page) => requestStarts.has(page));
  const pages = next.pages.map((page, index) => {
    const start = requestStarts.get(page);
    // Pagination reuses earlier pages captured before any in-flight heartbeats.
    if (hasFetchedPage && !start) {
      const cachedIndex = cached.pageParams.indexOf(next.pageParams[index]);
      return cached.pages[cachedIndex] ?? page;
    }
    if (start) requestStarts.delete(page);
    const initial =
      start && start !== cached ? locationsByMonitor(start) : undefined;
    if (!page.data) return page;
    const data = page.data.map((monitor) => {
      const probes = locations.get(monitor.id);
      if (!probes?.length || !monitor.locations?.length) return monitor;
      const readings = monitor.locations.map((probe) => {
        const old = probes.find((item) => item.probe_id === probe.probe_id);
        if (!old?.last_heartbeat_at) return probe;
        const time = Date.parse(old.last_heartbeat_at);
        const fetched = Date.parse(probe.last_heartbeat_at ?? "");
        if (Number.isNaN(time) || fetched > time) return probe;

        const before = initial
          ?.get(monitor.id)
          ?.find((item) => item.probe_id === probe.probe_id);
        const updated =
          before &&
          (before.last_heartbeat_at !== old.last_heartbeat_at ||
            before.online !== old.online ||
            before.status !== old.status ||
            before.last_ping !== old.last_ping);
        const reset =
          probe.last_heartbeat_at === null &&
          probe.status === null &&
          probe.last_ping === null;
        if (!updated && (reset || fetched === time)) return probe;
        return {
          ...probe,
          online: updated ? old.online : probe.online,
          status: old.status,
          last_ping: old.last_ping,
          last_heartbeat_at: old.last_heartbeat_at,
        };
      });
      return { ...monitor, locations: readings };
    });
    return { ...page, data };
  });
  return replaceEqualDeep(cached, { ...next, pages });
}
