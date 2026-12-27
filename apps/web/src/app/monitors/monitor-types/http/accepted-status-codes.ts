// The status classes a check can accept. There is no "1XX": the HTTP client answers an informational
// response itself and goes on to the final one, so the server takes no such class.
const STATUS_CLASSES = ["2XX", "3XX", "4XX", "5XX"];

// One status code a check can accept instead of a whole class, such as "200" or "301", from 100 to
// 599 as the server takes it
export const isStatusCode = (value: string): boolean => /^[1-5][0-9]{2}$/.test(value);

// The options of the accepted status codes: the classes, then the codes already chosen and the code
// typed in the search, in order, so that a code can be picked by typing it
export const acceptedStatusCodeOptions = (
  selected: string[],
  search: string
): { value: string; label: string }[] => {
  const codes = new Set(selected.filter(isStatusCode));
  const typed = search.trim();
  if (isStatusCode(typed)) codes.add(typed);
  return [...STATUS_CLASSES, ...[...codes].sort()].map((value) => ({ value, label: value }));
};
