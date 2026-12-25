import { ArrowDown, ArrowUp, Plus, Trash2 } from "lucide-react";
import { useEffect, useRef, useState } from "react";
import { useFormContext } from "react-hook-form";
import { getMonitors } from "@/api";
import { useMonitorGroups } from "@/app/monitors/components/groups/queries";
import { groupOptions } from "@/app/monitors/components/groups/tree";
import { readMonitorsInGroup } from "@/components/monitors-by-group";
import SearchableMonitorSelector from "@/components/searchable-monitor-selector";
import type { Option } from "@/components/searchable-multi-select";
import { Button } from "@/components/ui/button";
import { FormControl, FormField, FormItem, FormMessage } from "@/components/ui/form";
import { Input } from "@/components/ui/input";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select";
import { useLocalizedTranslation } from "@/hooks/useTranslation";
import { commonMutationErrorHandler } from "@/lib/utils";
import type { StatusPageFormValues } from "./create-edit-form";
import PageMonitorList from "./page-monitor-list";
import PageMonitorsDragAndDrop from "./page-monitors-drag-and-drop";
import {
  MAX_SECTION_NAME_LENGTH,
  OUTSIDE,
  addNewMonitors,
  addSection,
  moveSection,
  removeSection,
  setMonitors,
  type PageLayout,
} from "./section-layout";

let sectionsMade = 0;
// A key for a section that isn't saved yet
const newSectionKey = () => `new-${++sectionsMade}`;

// What gets the focus once a change to the sections has been drawn
type Focus = { key: string; on: "name" | "up" | "down" } | { on: "add" };

// The monitors of a status page: those in no section, then the sections, each with its own
const PageMonitorsEditor = ({
  onAddingChange,
  onAddingSectionChange,
}: {
  // Told when the picker's or a group section's monitors start and finish loading, so that the
  // form can hold its save until then
  onAddingChange: (adding: boolean) => void;
  onAddingSectionChange: (adding: boolean) => void;
}) => {
  const { t } = useLocalizedTranslation();
  const form = useFormContext<StatusPageFormValues>();
  const [monitors, sections] = form.watch(["monitors", "sections"]);
  const layout = { monitors, sections };
  // Read while rendering: the form tells a component only about the state it has read
  const { isSubmitted } = form.formState;
  // The page as it is now, which a change made after a load has to start from
  const current = (): PageLayout => ({
    monitors: form.getValues("monitors"),
    sections: form.getValues("sections"),
  });
  const apply = (next: PageLayout) => {
    form.setValue("monitors", next.monitors, { shouldDirty: true });
    // After a save was refused, the errors have to follow the sections as they move
    form.setValue("sections", next.sections, { shouldDirty: true, shouldValidate: isSubmitted });
  };
  const pick = (key: string) => (selected: Option[]) => apply(setMonitors(current(), key, selected));
  const removeMonitor = (key: string, list: Option[]) => (monitorId: string) =>
    pick(key)(list.filter((monitor) => monitor.value !== monitorId));

  const root = useRef<HTMLDivElement>(null);
  const addButton = useRef<HTMLButtonElement>(null);
  const focus = useRef<Focus | null>(null);
  useEffect(() => {
    const wanted = focus.current;
    focus.current = null;
    if (!wanted) return;
    if (wanted.on === "add") return addButton.current?.focus();
    const block = root.current?.querySelector(`[data-section="${wanted.key}"]`);
    const element = block?.querySelector<HTMLInputElement | HTMLButtonElement>(`[data-focus="${wanted.on}"]`);
    // A section that reached the top or the bottom can't move further: its other button gets it
    if (element?.disabled) {
      block?.querySelector<HTMLButtonElement>(`[data-focus="${wanted.on === "up" ? "down" : "up"}"]`)?.focus();
    } else element?.focus();
  }, [sections]);

  const groups = useMonitorGroups().data?.data ?? [];
  const [addingGroup, setAddingGroup] = useState(false);
  const addGroupSection = async (groupId: string) => {
    setAddingGroup(true);
    onAddingSectionChange(true);
    try {
      const found = await readMonitorsInGroup(
        groups,
        groupId,
        async (id, page, limit) =>
          (await getMonitors({ query: { page, limit, group_id: id }, throwOnError: true })).data.data ?? [],
        t("common.unnamed_monitor")
      );
      const name = groups.find((group) => group.id === groupId)?.name ?? "";
      apply(addSection(current(), { key: newSectionKey(), name, monitors: found }));
    } catch (error) {
      commonMutationErrorHandler(t("status_pages.sections.add_group_failed"))(error);
    } finally {
      setAddingGroup(false);
      onAddingSectionChange(false);
    }
  };

  return (
    <div className="space-y-3" ref={root}>
      <PageMonitorsDragAndDrop layout={layout} onMove={apply}>
        <div className="space-y-2" data-testid="page-monitors-outside">
          {sections.length > 0 && <h3 className="text-sm font-medium">{t("status_pages.sections.outside")}</h3>}
          {(monitors.length > 0 || sections.length > 0) && (
            <PageMonitorList
              containerKey={OUTSIDE}
              name=""
              monitors={monitors}
              emptyText={t("status_pages.sections.outside_empty")}
              onRemove={removeMonitor(OUTSIDE, monitors)}
            />
          )}
          <SearchableMonitorSelector
            value={monitors}
            onSelect={pick(OUTSIDE)}
            onAddAll={(found) => apply(addNewMonitors(current(), found))}
            onAddingChange={onAddingChange}
            hideSelected
          />
        </div>

        {sections.map((section, index) => {
          const name = section.name.trim() || t("status_pages.sections.unnamed", { number: index + 1 });
          const move = (step: -1 | 1) => {
            focus.current = { key: section.key, on: step < 0 ? "up" : "down" };
            apply(moveSection(current(), section.key, step));
          };
          return (
            <div
              key={section.key}
              role="group"
              aria-label={name}
              className="space-y-2 rounded-lg border p-3"
              data-section={section.key}
              data-testid="status-page-section-editor"
            >
              <FormField
                // A section that moved takes another place in the form's values
                key={index}
                control={form.control}
                name={`sections.${index}.name`}
                render={({ field }) => (
                  <FormItem>
                    <div className="flex items-center gap-1">
                      <FormControl>
                        <Input
                          {...field}
                          data-focus="name"
                          className="min-w-0 flex-1 font-medium"
                          aria-label={t("status_pages.sections.name")}
                          placeholder={t("status_pages.sections.name")}
                        />
                      </FormControl>
                      <Button
                        type="button"
                        variant="ghost"
                        size="icon"
                        data-focus="up"
                        disabled={index === 0}
                        aria-label={t("status_pages.sections.move_up", { name })}
                        onClick={() => move(-1)}
                      >
                        <ArrowUp aria-hidden />
                      </Button>
                      <Button
                        type="button"
                        variant="ghost"
                        size="icon"
                        data-focus="down"
                        disabled={index === sections.length - 1}
                        aria-label={t("status_pages.sections.move_down", { name })}
                        onClick={() => move(1)}
                      >
                        <ArrowDown aria-hidden />
                      </Button>
                      <Button
                        type="button"
                        variant="ghost"
                        size="icon"
                        aria-label={t("status_pages.sections.remove", { name })}
                        onClick={() => {
                          focus.current = { on: "add" };
                          apply(removeSection(current(), section.key));
                        }}
                      >
                        <Trash2 aria-hidden />
                      </Button>
                    </div>
                    <FormMessage values={{ max: MAX_SECTION_NAME_LENGTH }} />
                  </FormItem>
                )}
              />
              <PageMonitorList
                containerKey={section.key}
                name={name}
                monitors={section.monitors}
                emptyText={t("status_pages.sections.empty")}
                onRemove={removeMonitor(section.key, section.monitors)}
              />
              <SearchableMonitorSelector value={section.monitors} onSelect={pick(section.key)} hideSelected bulk={false} />
            </div>
          );
        })}
      </PageMonitorsDragAndDrop>

      <div className="flex flex-wrap gap-2">
        <Button
          ref={addButton}
          type="button"
          variant="outline"
          onClick={() => {
            const key = newSectionKey();
            focus.current = { key, on: "name" };
            apply(addSection(current(), { key, name: "", monitors: [] }));
          }}
        >
          <Plus aria-hidden />
          {t("status_pages.sections.add")}
        </Button>
        {groups.length > 0 && (
          // As the picker's group field: a pick adds the section and leaves the field empty
          <Select value="" onValueChange={addGroupSection} disabled={addingGroup}>
            <SelectTrigger className="w-full sm:w-auto" aria-label={t("status_pages.sections.add_group")}>
              <SelectValue placeholder={t("status_pages.sections.add_group")} />
            </SelectTrigger>
            <SelectContent>
              {groupOptions(groups).map((group) => (
                <SelectItem key={group.id} value={group.id}>
                  {group.label}
                </SelectItem>
              ))}
            </SelectContent>
          </Select>
        )}
      </div>
      {sections.length > 0 && (
        <p className="text-sm text-muted-foreground">{t("status_pages.sections.remove_hint")}</p>
      )}
    </div>
  );
};

export default PageMonitorsEditor;
