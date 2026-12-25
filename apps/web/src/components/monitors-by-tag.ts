import type { Option } from "./searchable-multi-select";

// How many monitors one request reads when adding a tag's monitors: the most the list takes
export const MONITORS_BY_TAG_PAGE_SIZE = 1000;

// Every monitor with the tag, read a page at a time until a page comes back short
export const readMonitorsWithTag = async (
  fetchPage: (page: number, limit: number) => Promise<{ id?: string; name?: string }[]>,
  unnamed: string
): Promise<Option[]> => {
  const monitors: Option[] = [];
  for (let page = 0; ; page++) {
    const found = await fetchPage(page, MONITORS_BY_TAG_PAGE_SIZE);
    for (const monitor of found) {
      if (monitor.id) monitors.push({ value: monitor.id, label: monitor.name || unnamed });
    }
    if (found.length < MONITORS_BY_TAG_PAGE_SIZE) return monitors;
  }
};

// The selection with the monitors added after it, each once: the monitors already chosen keep
// their place
export const addMonitors = (selected: Option[], monitors: Option[]): Option[] => {
  const chosen = new Set(selected.map((monitor) => monitor.value));
  const added = monitors.filter((monitor) => {
    if (chosen.has(monitor.value)) return false;
    chosen.add(monitor.value);
    return true;
  });
  return [...selected, ...added];
};
