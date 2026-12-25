import type { QueryClient, QueryFilters } from "@tanstack/react-query";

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
      if (cache.get(query.queryHash) === query && query.state.data === shown) queryClient.setQueryData(query.queryKey, data);
    }
  };
};
