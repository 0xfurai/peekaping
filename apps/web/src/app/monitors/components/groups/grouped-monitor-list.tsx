import { useLocation } from "react-router-dom";
import { FolderPlus } from "lucide-react";
import { LoadError } from "@/components/load-error";
import { Button } from "@/components/ui/button";
import { Skeleton } from "@/components/ui/skeleton";
import { useDelayedLoading } from "@/hooks/useDelayedLoading";
import { useLocalizedTranslation } from "@/hooks/useTranslation";
import { workspaceIdFromPathname } from "@/lib/workspace-path";
import { MonitorsEmptyState } from "../monitors-empty-state";
import GroupMonitors from "./group-monitors";
import GroupSection from "./group-section";
import { useMonitorGroups } from "./queries";
import { buildGroupTree } from "./tree";
import { useCollapsedGroups } from "./use-collapsed-groups";

// The monitor list as it is while nothing filters it: the groups first, then the ungrouped
// monitors (GLOSSARY "Monitor group").
const GroupedMonitors = ({ workspaceId }: { workspaceId: string }) => {
  const { t } = useLocalizedTranslation();
  const { data, isLoading, isError, refetch } = useMonitorGroups();
  const { collapsed, toggle } = useCollapsedGroups(workspaceId);
  const loading = useDelayedLoading(isLoading, 300);
  const groups = data?.data ?? [];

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
    <div>
      <div className="mb-2 flex justify-end">
        <Button variant="outline" size="sm">
          <FolderPlus aria-hidden />
          {t("monitor_groups.new_group")}
        </Button>
      </div>
      {buildGroupTree(groups).map((node) => (
        <GroupSection key={node.group.id} node={node} collapsed={collapsed} onToggle={toggle} />
      ))}
      <GroupMonitors groupId="" empty={groups.length === 0 && <MonitorsEmptyState />} />
    </div>
  );
};

const GroupedMonitorList = () => {
  const { pathname } = useLocation();
  const workspaceId = workspaceIdFromPathname(pathname) ?? "";
  return <GroupedMonitors key={workspaceId} workspaceId={workspaceId} />;
};

export default GroupedMonitorList;
