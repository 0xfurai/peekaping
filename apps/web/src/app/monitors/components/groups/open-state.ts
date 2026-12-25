// Which groups of a workspace are closed, remembered in the browser. The closed ones are stored,
// so that a new group starts open. Storage can be unavailable (private windows, blocked cookies),
// and then every group is open and nothing is remembered. The id of a group that is gone matches
// no group, and stays harmlessly.

const storageKey = (workspaceId: string) =>
  `peekaping:monitor-groups:collapsed:${workspaceId.toLowerCase()}`;

export const readCollapsed = (workspaceId: string): Set<string> => {
  try {
    const stored: unknown = JSON.parse(localStorage.getItem(storageKey(workspaceId)) ?? "[]");
    if (!Array.isArray(stored) || !stored.every((id) => typeof id === "string")) return new Set();
    return new Set(stored);
  } catch {
    return new Set();
  }
};

export const writeCollapsed = (workspaceId: string, collapsed: Set<string>): void => {
  try {
    localStorage.setItem(storageKey(workspaceId), JSON.stringify([...collapsed]));
  } catch {
    // Nothing to remember it in
  }
};
