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

// A heartbeat can arrive while any of the pages are in flight. Keep only
// the newer reading, letting the server refresh membership and liveness.
export function reconcileLocations(previous: unknown, incoming: unknown) {
  const cached = previous as MonitorList | undefined;
  const next = incoming as MonitorList;
  if (!cached) return next;
  const locations = new Map(
    cached.pages.flatMap((page) =>
      (page.data ?? []).map(
        (monitor) => [monitor.id, monitor.locations] as const
      )
    )
  );
  const pages = next.pages.map((page) => ({
    ...page,
    data:
      page.data?.map((monitor) => {
        const probes = locations.get(monitor.id);
        if (!probes?.length || !monitor.locations?.length) return monitor;
        return {
          ...monitor,
          locations: monitor.locations.map((probe) => {
            const old = probes.find((item) => item.probe_id === probe.probe_id);
            if (!old?.last_heartbeat_at) return probe;
            const time = Date.parse(old.last_heartbeat_at);
            const fetched = Date.parse(probe.last_heartbeat_at ?? "");
            if (Number.isNaN(time) || fetched >= time) return probe;
            return {
              ...probe,
              status: old.status,
              last_ping: old.last_ping,
              last_heartbeat_at: old.last_heartbeat_at,
            };
          }),
        };
      }) ?? page.data,
  }));
  return replaceEqualDeep(cached, { ...next, pages });
}
