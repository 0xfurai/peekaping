import { useState } from "react";
import { useLocation } from "react-router-dom";
import { Check, FolderPlus, Pencil } from "lucide-react";
import { LoadError } from "@/components/load-error";
import { Button } from "@/components/ui/button";
import { Skeleton } from "@/components/ui/skeleton";
import { useDelayedLoading } from "@/hooks/useDelayedLoading";
import { useLocalizedTranslation } from "@/hooks/useTranslation";
import { workspaceIdFromPathname } from "@/lib/workspace-path";
import { MonitorsEmptyState } from "../monitors-empty-state";
import { GroupListContext } from "./group-list-context";
import GroupMonitors from "./group-monitors";
import { GroupSections } from "./group-section";
import MonitorDragAndDrop from "./monitor-drag-and-drop";
import { useMonitorGroups } from "./queries";
import { buildGroupTree } from "./tree";
import { useCollapsedGroups } from "./use-collapsed-groups";
import { useGroupActions } from "./use-group-actions";
import UngroupedArea from "./ungrouped-area";
import { useLiveGroupStatus } from "./use-live-group-status";

// The monitor list as it is while nothing filters it: the groups first, then the ungrouped
// monitors (GLOSSARY "Monitor group").
const GroupedMonitors = ({ workspaceId }: { workspaceId: string }) => {
  const { t } = useLocalizedTranslation();
  const { data, isLoading, isError, refetch } = useMonitorGroups();
  useLiveGroupStatus();
  const { collapsed, toggle } = useCollapsedGroups(workspaceId);
  // Not remembered: a visit starts with a list that only shows
  const [editing, setEditing] = useState(false);
  const loading = useDelayedLoading(isLoading, 300);
  const groups = data?.data ?? [];
  const { actions, createTopLevel, newGroupButton, dialogs } = useGroupActions((parentId) => {
    if (collapsed.has(parentId)) toggle(parentId);
  });

  if (isError && !data) return <LoadError onRetry={() => refetch()} />;
  if (!data) {
    return loading ? (
      <div className="flex flex-col space-y-2 mb-2">
        {Array.from({ length: 7 }, (_, i) => (
          <Skeleton key={i} className="h-[68px] w-full rounded-xl" />
        ))}
      </div>
    ) : null;
  }

  return (
    <GroupListContext.Provider value={{ groups, editing, collapsed, toggle, actions }}>
      <div className="mb-2 flex justify-end gap-2">
        {editing && (
          <Button ref={newGroupButton} variant="outline" size="sm" onClick={createTopLevel}>
            <FolderPlus aria-hidden />
            {t("monitor_groups.new_group")}
          </Button>
        )}
        <Button variant={editing ? "default" : "ghost"} size="sm" onClick={() => setEditing(!editing)}>
          {editing ? <Check aria-hidden /> : <Pencil aria-hidden />}
          {t(editing ? "monitor_groups.edit_done" : "monitor_groups.edit")}
        </Button>
      </div>
      <MonitorDragAndDrop groups={groups}>
        <GroupSections nodes={buildGroupTree(groups)} />
        <UngroupedArea hasGroups={groups.length > 0}>
          <GroupMonitors groupId="" empty={groups.length === 0 && <MonitorsEmptyState />} />
        </UngroupedArea>
      </MonitorDragAndDrop>
      {dialogs}
    </GroupListContext.Provider>
  );
};

const GroupedMonitorList = () => {
  const { pathname } = useLocation();
  const workspaceId = workspaceIdFromPathname(pathname) ?? "";
  return <GroupedMonitors key={workspaceId} workspaceId={workspaceId} />;
};

export default GroupedMonitorList;
