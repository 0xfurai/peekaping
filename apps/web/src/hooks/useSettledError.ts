import { useState } from "react";
import type { UseQueryResult } from "@tanstack/react-query";

/**
 * The error of a query, kept while the query is fetched again. A refetch after a failed fetch (a
 * laptop wakes and reconnects, say) clears the error until it settles, and what a page shows for
 * that error would unmount, with anything typed into it. `of` is what the query is about: the error
 * of one page is not another's.
 */
export const useSettledError = (
  of: string | undefined,
  { isPending, isFetched, error }: Pick<UseQueryResult, "isPending" | "isFetched" | "error">
) => {
  const [settled, setSettled] = useState({ of, error });
  if (!isPending && (settled.of !== of || settled.error !== error)) setSettled({ of, error });
  return isPending && isFetched && settled.of === of ? settled.error : error;
};
