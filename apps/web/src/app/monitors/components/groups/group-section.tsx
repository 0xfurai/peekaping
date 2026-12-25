import { ChevronDown, ChevronRight } from "lucide-react";
import { useId } from "react";
import { useLocalizedTranslation } from "@/hooks/useTranslation";
import { useGroupList } from "./group-list-context";
import GroupMenuButton from "./group-menu-button";
import GroupMonitors from "./group-monitors";
import GroupStatus from "./group-status";
import type { GroupNode } from "./tree";


// A group: its header, and while open the groups inside it and then its own monitors. A closed
// group loads no monitors.
const GroupSection = ({ node }: { node: GroupNode }) => {
  const { group, children } = node;
  const { collapsed, toggle } = useGroupList();
  const { t } = useLocalizedTranslation();
  const bodyId = useId();
  const open = !collapsed.has(group.id);
  const Chevron = open ? ChevronDown : ChevronRight;

  return (
    <section data-testid="monitor-group" aria-label={group.name}>
      <div className="mb-2 flex items-center gap-2 rounded-xl border bg-muted/50 px-2 py-1" data-testid="monitor-group-header">
        <button
          type="button"
          className="flex min-w-0 flex-1 cursor-pointer flex-wrap items-center gap-x-3 gap-y-1 rounded-md py-1 text-left"
          aria-expanded={open}
          aria-controls={open ? bodyId : undefined}
          onClick={() => toggle(group.id)}
        >
          <Chevron className="w-4 h-4 shrink-0" aria-hidden />
          <span className="min-w-0 flex-1 truncate font-bold">{group.name}</span>
          <GroupStatus status={group.status} />
          <span className="text-sm text-muted-foreground">
            {t("monitor_groups.running_count", {
              running: group.running_monitor_count,
              total: group.monitor_count,
            })}
          </span>
        </button>
        <GroupMenuButton group={group} />
      </div>

      {open && (
        <div id={bodyId} className="ml-2 border-l pl-2 sm:ml-4 sm:pl-3">
          {children.map((child) => (
            <GroupSection key={child.group.id} node={child} />
          ))}
          <GroupMonitors
            groupId={group.id}
            empty={
              children.length === 0 && (
                <p className="mb-2 rounded-xl border border-dashed px-3 py-3 text-sm text-muted-foreground">
                  {t("monitor_groups.empty")}
                </p>
              )
            }
          />
        </div>
      )}
    </section>
  );
};

export default GroupSection;
