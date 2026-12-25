import type { QueryClient, QueryFilters } from "@tanstack/react-query";

// What a query showed for a change that was undone too late to take it back, since a newer change was
// on top, with what it held before. An undo of the newer change goes past it.
const undone = new WeakMap<object, unknown>();

const beforeUndone = (data: unknown): unknown => {
  let before = data;
  while (typeof before === "object" && before !== null && undone.has(before)) before = undone.get(before);
  return before;
};

// Runs change, which writes to the matching queries, and gives back a function that undoes it. A
// query that was written again since keeps the newer data. One dropped from the cache since is left
// alone too: that happens when another workspace is opened or another user signs in, and their
// queries have the same keys.
export const changeWithUndo = (queryClient: QueryClient, filters: QueryFilters[], change: () => void) => {
  const cache = queryClient.getQueryCache();
  const held = filters
    .flatMap((filter) => cache.findAll(filter))
    .map((query) => ({ query, data: query.state.data }));
  change();
  const changed = held.map(({ query, data }) => ({ query, data, shown: query.state.data }));
  return () => {
    for (const { query, data, shown } of changed) {
      if (cache.get(query.queryHash) !== query || shown === data) continue;
      if (query.state.data === shown) queryClient.setQueryData(query.queryKey, beforeUndone(data));
      else if (typeof shown === "object" && shown !== null) undone.set(shown, data);
    }
  };
};
