import { useState } from "react";
import type { UseQueryResult } from "@tanstack/react-query";

/**
 * The error of a query, kept while the query is fetched again. A refetch after a failed fetch (a
 * laptop wakes and reconnects, say) clears the error until it settles, and what a page shows for
 * that error would unmount, with anything typed into it.
 */
export const useSettledError = ({ isPending, isFetched, error }: Pick<UseQueryResult, "isPending" | "isFetched" | "error">) => {
  const [settled, setSettled] = useState(error);
  if (!isPending && settled !== error) setSettled(error);
  return isPending && isFetched ? settled : error;
};
