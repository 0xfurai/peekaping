import { QueryClient, QueryObserver } from "@tanstack/react-query";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { getMonitorGroupsQueryKey } from "@/api/@tanstack/react-query.gen";
import { createGroupRefresh } from "./group-refresh";

beforeEach(() => vi.useFakeTimers());
afterEach(() => vi.useRealTimers());

// The groups as a list on the page reads them
const show = (queryFn: () => Promise<string>) => {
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
});
