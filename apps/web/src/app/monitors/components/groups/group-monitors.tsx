import { SortableContext } from "@dnd-kit/sortable";
import { useCallback } from "react";
import type { MonitorMonitorResponseDto } from "@/api";
import { LoadError } from "@/components/load-error";
import { Skeleton } from "@/components/ui/skeleton";
import { useDelayedLoading } from "@/hooks/useDelayedLoading";
import { useIntersectionObserver } from "@/hooks/useIntersectionObserver";
import { cn } from "@/lib/utils";
import { useProbes } from "@/hooks/useProbes";
import { useGroupMonitors } from "./queries";
import SortableMonitorCard from "./sortable-monitor-card";

const Loading = ({ rows }: { rows: number }) => (
  <div className="flex flex-col gap-2 border-t p-4">
    {Array.from({ length: rows }, (_, i) => (
      <Skeleton key={i} className="h-11 w-full rounded-md" />
    ))}
  </div>
);

interface GroupMonitorsProps {
  // "" for the monitors in no group
  groupId: string;
  // Shown once the group is known to hold no monitor
  empty?: React.ReactNode;
}

// The cards of the monitors directly in one group, or in none. More load as the end comes into view.
const GroupMonitors = ({ groupId, empty }: GroupMonitorsProps) => {
  const {
    data,
    isLoading,
    isError,
    refetch,
    fetchNextPage,
    hasNextPage,
    isFetchingNextPage,
    isFetchNextPageError: moreFailed,
  } = useGroupMonitors(groupId);
  const { hasRemoteProbe, monitorProbes, unsupportedProbeIds } = useProbes();
  const monitors = (data?.pages.flatMap((page) => page.data || []) || []) as MonitorMonitorResponseDto[];

  const handleObserver = useCallback(
    ([entry]: IntersectionObserverEntry[]) => {
      // After a page that failed, the next try is the user's
      if (entry.isIntersecting && hasNextPage && !isFetchingNextPage && !moreFailed) fetchNextPage();
    },
    [fetchNextPage, hasNextPage, isFetchingNextPage, moreFailed]
  );
  const { ref: sentinelRef } = useIntersectionObserver<HTMLDivElement>(handleObserver);

  const loading = useDelayedLoading(isLoading, 300);
  const loadingMore = useDelayedLoading(isFetchingNextPage, 300);

  if (isError && !data) {
    return (
      <div className="mb-2 px-3 py-3">
        <LoadError onRetry={() => refetch()} />
      </div>
    );
  }

  return (
    <>
      {loading && <Loading rows={2} />}
      {!isLoading && monitors.length === 0 && empty}
      <SortableContext items={monitors.map((monitor) => `monitor:${monitor.id}`)}>
        {/* A group draws its own panel. The first row's rule is under the ungrouped panel's edge. */}
        <div className={cn(!groupId && monitors.length > 0 && "mb-5 rounded-2xl border bg-card shadow-panel [&>*:first-child_[data-testid=monitor-card]]:border-t-0")}>
          {monitors.map((monitor, index) => (
            <SortableMonitorCard
              key={monitor.id}
              monitor={monitor}
              index={index}
              probes={hasRemoteProbe ? monitorProbes(monitor.probe_ids) : undefined}
              unsupportedProbeIds={hasRemoteProbe ? unsupportedProbeIds(monitor) : undefined}
            />
          ))}
        </div>
      </SortableContext>
      <div ref={sentinelRef} style={{ height: 1 }} />
      {loadingMore && <Loading rows={3} />}
      {moreFailed && !isFetchingNextPage && (
        <div className="mb-2 px-3 py-3">
          <LoadError onRetry={() => fetchNextPage()} />
        </div>
      )}
    </>
  );
};

export default GroupMonitors;
