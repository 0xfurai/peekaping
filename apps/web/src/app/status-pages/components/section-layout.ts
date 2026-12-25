import type { StatusPageStatusPageSectionResponseDto } from "@/api/types.gen";
import { addMonitors } from "@/components/monitors-by-tag";
import type { Option } from "@/components/searchable-multi-select";

// The monitors of a status page as its editor holds them: those in no section, and then the
// sections, each list in the order the public page shows it. A monitor is in one list, once.

export interface SectionDraft {
  // Tells the sections apart in the editor: a saved section's ID, or one made up for a new section
  key: string;
  name: string;
  monitors: Option[];
}

export interface PageLayout {
  // In no section
  monitors: Option[];
  sections: SectionDraft[];
}

// The most characters a section's name has, as the server counts them
export const MAX_SECTION_NAME_LENGTH = 150;

// The key of the list of monitors in no section
export const OUTSIDE = "";

const listOf = (layout: PageLayout, key: string): Option[] =>
  key === OUTSIDE ? layout.monitors : (layout.sections.find((section) => section.key === key)?.monitors ?? []);

export const containerOf = (layout: PageLayout, monitorId: string): string | undefined =>
  [OUTSIDE, ...layout.sections.map((section) => section.key)].find((key) =>
    listOf(layout, key).some((monitor) => monitor.value === monitorId)
  );

// Every list of the page, mapped
const mapLists = (layout: PageLayout, map: (monitors: Option[], key: string) => Option[]): PageLayout => ({
  monitors: map(layout.monitors, OUTSIDE),
  sections: layout.sections.map((section) => ({ ...section, monitors: map(section.monitors, section.key) })),
});

const without = (monitors: Option[], taken: Set<string>) => monitors.filter((monitor) => !taken.has(monitor.value));

// The page as the server answers it. monitors are the ones that could be read, in any order: the
// server's lists give the order, and one that wasn't read is left out.
export const layoutFromStatusPage = (
  monitorIds: string[],
  sections: StatusPageStatusPageSectionResponseDto[],
  monitors: Option[]
): PageLayout => {
  const byId = new Map(monitors.map((monitor) => [monitor.value, monitor]));
  const read = (ids: string[]) => ids.flatMap((id) => byId.get(id) ?? []);
  const inSection = new Set(sections.flatMap((section) => section.monitor_ids));
  return {
    monitors: read(monitorIds.filter((id) => !inSection.has(id))),
    sections: sections.map(({ id, name, monitor_ids }) => ({ key: id, name, monitors: read(monitor_ids) })),
  };
};

// What a create or an update sends: every monitor of the page, and the sections
export const toPayload = ({ monitors, sections }: PageLayout) => {
  const ids = (list: Option[]) => list.map((monitor) => monitor.value);
  return {
    monitor_ids: ids([...monitors, ...sections.flatMap((section) => section.monitors)]),
    sections: sections.map((section) => ({ name: section.name, monitor_ids: ids(section.monitors) })),
  };
};

// Gives one list these monitors. One that was in another list moves to this one.
export const setMonitors = (layout: PageLayout, key: string, monitors: Option[]): PageLayout => {
  const taken = new Set(monitors.map((monitor) => monitor.value));
  return mapLists(layout, (list, listKey) => (listKey === key ? monitors : without(list, taken)));
};

// Adds to the monitors in no section those that aren't on the page yet. The others stay where they are.
export const addNewMonitors = (layout: PageLayout, monitors: Option[]): PageLayout => {
  const found = monitors.filter((monitor) => containerOf(layout, monitor.value) === undefined);
  return { ...layout, monitors: addMonitors(layout.monitors, found) };
};

// Adds a section after the others. Its monitors that were on the page move into it, and one that is
// given twice is in it once.
export const addSection = (layout: PageLayout, section: SectionDraft): PageLayout =>
  setMonitors(
    { ...layout, sections: [...layout.sections, { ...section, monitors: [] }] },
    section.key,
    addMonitors([], section.monitors)
  );

// Removes a section and keeps its monitors on the page, after those in no section
export const removeSection = (layout: PageLayout, key: string): PageLayout => ({
  monitors: [...layout.monitors, ...listOf(layout, key)],
  sections: layout.sections.filter((section) => section.key !== key),
});

// Moves a section up (-1) or down (1)
export const moveSection = (layout: PageLayout, key: string, step: -1 | 1): PageLayout => {
  const from = layout.sections.findIndex((section) => section.key === key);
  const to = from + step;
  if (from < 0 || to < 0 || to >= layout.sections.length) return layout;
  const sections = [...layout.sections];
  [sections[from], sections[to]] = [sections[to], sections[from]];
  return { ...layout, sections };
};

// Puts a monitor of the page at the index of a list
export const moveMonitor = (layout: PageLayout, monitorId: string, key: string, index: number): PageLayout => {
  const from = containerOf(layout, monitorId);
  if (from === undefined) return layout;
  const monitor = listOf(layout, from).find((m) => m.value === monitorId)!;
  const taken = new Set([monitorId]);
  return mapLists(layout, (list, listKey) => {
    const rest = without(list, taken);
    return listKey === key ? [...rest.slice(0, index), monitor, ...rest.slice(index)] : rest;
  });
};

// What a dragged monitor is dropped on: another monitor's row, or the end of a list
export type DropPlace = { kind: "row"; id: string } | { kind: "end"; key: string };

export interface Drop {
  // The list it goes into, and its index there
  key: string;
  index: number;
  // Where the drop line shows, seen from the row or the end it is over
  side: "before" | "after";
}

// Where a drop puts the monitor, or null when it changes nothing. below says whether the pointer is
// on the row's lower half, and is undefined for a keyboard drag: the monitor then takes the row's
// place in its own list, and goes before the row in another.
export const resolveDrop = (
  layout: PageLayout,
  monitorId: string,
  place: DropPlace,
  below: boolean | undefined
): Drop | null => {
  const from = containerOf(layout, monitorId);
  if (from === undefined || (place.kind === "row" && place.id === monitorId)) return null;
  const key = place.kind === "end" ? place.key : containerOf(layout, place.id);
  if (key === undefined) return null;

  const at = listOf(layout, from).findIndex((monitor) => monitor.value === monitorId);
  const rest = listOf(layout, key).filter((monitor) => monitor.value !== monitorId);
  let drop: Drop;
  if (place.kind === "end") {
    // The keyboard reaches the end of the monitor's own list on its last row
    if (key === from && below === undefined) return null;
    drop = { key, index: rest.length, side: "before" };
  } else if (below === undefined && key === from) {
    const over = listOf(layout, key).findIndex((monitor) => monitor.value === place.id);
    drop = { key, index: over, side: over > at ? "after" : "before" };
  } else {
    const over = rest.findIndex((monitor) => monitor.value === place.id);
    drop = { key, index: over + (below ? 1 : 0), side: below ? "after" : "before" };
  }
  return drop.key === from && drop.index === at ? null : drop;
};
