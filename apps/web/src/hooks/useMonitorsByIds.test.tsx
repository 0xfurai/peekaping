import { describe, expect, it } from "vitest";
import { renderToStaticMarkup } from "react-dom/server";
import { onlineManager, QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { getMonitorsBatchQueryKey } from "@/api/@tanstack/react-query.gen";
import { MONITORS_BATCH_SIZE, useMonitorsByIds } from "./useMonitorsByIds";

const ids = (from: number, to: number) => Array.from({ length: to - from }, (_, i) => `m${from + i}`);
const key = (batch: string[]) => getMonitorsBatchQueryKey({ query: { ids: batch.join(",") } });
const answer = (batch: string[]) => ({ message: "", data: batch.map((id) => ({ id, name: id })) });

const read = (queryClient: QueryClient, wanted: string[] | null) => {
  let result: ReturnType<typeof useMonitorsByIds> | undefined;
  const Reader = () => {
    result = useMonitorsByIds(wanted);
    return null;
  };
  renderToStaticMarkup(
    <QueryClientProvider client={queryClient}>
      <Reader />
    </QueryClientProvider>
  );
  return result!;
};

describe("useMonitorsByIds", () => {
  it("reads nothing without ids", () => {
    expect(read(new QueryClient(), null)).toMatchObject({ monitors: [], isLoading: false, isError: false });
  });

  it("reads more monitors than one request takes in batches", () => {
    const queryClient = new QueryClient();
    const first = ids(0, MONITORS_BATCH_SIZE);
    const second = ids(MONITORS_BATCH_SIZE, MONITORS_BATCH_SIZE + 1);
    queryClient.setQueryData(key(first), answer(first));
    queryClient.setQueryData(key(second), answer(second));

    const { monitors, isLoading, isError } = read(queryClient, [...first, ...second]);

    expect(monitors.map((monitor) => monitor.id)).toEqual([...first, ...second]);
    expect({ isLoading, isError }).toEqual({ isLoading: false, isError: false });
  });

  it("says so when one batch can't be read", async () => {
    const queryClient = new QueryClient({ defaultOptions: { queries: { retry: false, retryOnMount: false } } });
    const first = ids(0, MONITORS_BATCH_SIZE);
    const second = ids(MONITORS_BATCH_SIZE, MONITORS_BATCH_SIZE + 1);
    queryClient.setQueryData(key(first), answer(first));
    await queryClient.prefetchQuery({ queryKey: key(second), queryFn: () => Promise.reject(new Error("400")) });

    expect(read(queryClient, [...first, ...second])).toMatchObject({ isLoading: false, isError: true });
  });

  it("is loading while a batch waits for the network", () => {
    onlineManager.setOnline(false);
    try {
      expect(read(new QueryClient(), ids(0, 1))).toMatchObject({ isLoading: true, isError: false });
    } finally {
      onlineManager.setOnline(true);
    }
  });
});
