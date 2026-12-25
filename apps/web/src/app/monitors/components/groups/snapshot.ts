import type { QueryClient, QueryFilters } from "@tanstack/react-query";

// Remembers what the matching queries hold, and gives back a function that puts it back. A query
// dropped from the cache since is left alone: that happens when another workspace is opened or
// another user signs in, and their queries have the same keys.
export const takeSnapshot = (queryClient: QueryClient, ...filters: QueryFilters[]) => {
  const cache = queryClient.getQueryCache();
  const held = filters
    .flatMap((filter) => cache.findAll(filter))
    .map((query) => ({ query, data: query.state.data }));
  return () => {
    for (const { query, data } of held) {
      if (cache.get(query.queryHash) === query) queryClient.setQueryData(query.queryKey, data);
    }
  };
};
