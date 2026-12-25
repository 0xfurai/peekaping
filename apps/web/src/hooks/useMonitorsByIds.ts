import { useQueries } from "@tanstack/react-query";
import { getMonitorsBatchOptions } from "@/api/@tanstack/react-query.gen";

// The most monitors GET /monitors/batch answers for: it refuses a request with more ids
export const MONITORS_BATCH_SIZE = 100;

// The monitors with these ids, read a batch at a time. isError says that
// some of them couldn't be read: a form that opened without those would save the list without them.
export const useMonitorsByIds = (saved: string[] | null | undefined) => {
  const ids = saved ?? [];
  const batches = Array.from({ length: Math.ceil(ids.length / MONITORS_BATCH_SIZE) }, (_, i) =>
    ids.slice(i * MONITORS_BATCH_SIZE, (i + 1) * MONITORS_BATCH_SIZE)
  );
  const queries = useQueries({
    queries: batches.map((batch) => getMonitorsBatchOptions({ query: { ids: batch.join(",") } })),
  });

  return {
    monitors: queries.flatMap((query) => query.data?.data ?? []),
    // Pending rather than isLoading, which is false for a read that waits for the network
    isLoading: queries.some((query) => query.isPending),
    isError: queries.some((query) => query.isLoadingError),
    refetch: () => queries.filter((query) => query.isError).forEach((query) => void query.refetch()),
  };
};
