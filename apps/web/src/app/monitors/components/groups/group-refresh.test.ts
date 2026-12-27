import { QueryClient, QueryObserver } from "@tanstack/react-query";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { getMonitorGroupsQueryKey } from "@/api/@tanstack/react-query.gen";
import { createGroupRefresh } from "./group-refresh";

beforeEach(() => vi.useFakeTimers());
afterEach(() => vi.useRealTimers());

// The groups as a list on the page reads them
const show = (queryFn: (context: { signal: AbortSignal }) => Promise<string>) => {
  const client = new QueryClient({ defaultOptions: { queries: { retry: false } } });
  const queryKey = getMonitorGroupsQueryKey();
  client.setQueryData(queryKey, "before");
  const observer = new QueryObserver<unknown>(client, { queryKey, queryFn, staleTime: Infinity });
  return { client, hide: observer.subscribe(() => {}), held: () => client.getQueryData(queryKey) };
};

describe("createGroupRefresh", () => {
  it("tries again after a read that failed, until one succeeds", async () => {
    const read = vi.fn<() => Promise<string>>().mockRejectedValueOnce(new Error("offline")).mockResolvedValue("after");
    const { client, held } = show(read);

    createGroupRefresh(client).call();
    await vi.advanceTimersByTimeAsync(500);
    expect(held()).toBe("before");
    await vi.advanceTimersByTimeAsync(3000);
    expect(held()).toBe("after");
    await vi.advanceTimersByTimeAsync(10_000);
    expect(read).toHaveBeenCalledTimes(2);
  });

  it("stops trying once the list isn't shown", async () => {
    const read = vi.fn<() => Promise<string>>().mockRejectedValue(new Error("offline"));
    const { client, hide } = show(read);

    const refresh = createGroupRefresh(client);
    refresh.call();
    await vi.advanceTimersByTimeAsync(500);
    hide();
    await vi.advanceTimersByTimeAsync(10_000);
    // The one that was waiting finds nobody to read for
    expect(read).toHaveBeenCalledTimes(1);
  });

  it("doesn't start again when a read under way fails after it was cancelled", async () => {
    let fail = () => {};
    const read = vi.fn(() => new Promise<string>((_, reject) => (fail = () => reject(new Error("offline")))));
    const { client } = show(read);

    const refresh = createGroupRefresh(client);
    refresh.call();
    await vi.advanceTimersByTimeAsync(500);
    refresh.cancel();
    fail();
    await vi.advanceTimersByTimeAsync(10_000);
    expect(read).toHaveBeenCalledTimes(1);
  });

  it("lets a slow read finish, and reads once more for what came during it", async () => {
    const aborted = vi.fn();
    let reads = 0;
    const read = vi.fn(
      ({ signal }: { signal: AbortSignal }) =>
        new Promise<string>((resolve) => {
          signal.addEventListener("abort", aborted);
          const answer = `read ${++reads}`;
          setTimeout(() => resolve(answer), 5000);
        })
    );
    const { client, held } = show(read);

    const refresh = createGroupRefresh(client);
    refresh.call();
    await vi.advanceTimersByTimeAsync(1000);
    refresh.call();
    await vi.advanceTimersByTimeAsync(4500);
    expect(held()).toBe("read 1");
    await vi.advanceTimersByTimeAsync(20_000);
    expect(held()).toBe("read 2");
    expect(read).toHaveBeenCalledTimes(2);
    expect(aborted).not.toHaveBeenCalled();
  });
});
