import { StatusDot } from "@/components/status-dot";
import { useLocalizedTranslation } from "@/hooks/useTranslation";
import { cn } from "@/lib/utils";
import { getMonitorStatusView } from "../monitor-status";

// A group's status. A group with no running monitor has none, which is never shown as Up.
const GroupStatus = ({ status }: { status: number | null }) => {
  const { t } = useLocalizedTranslation();
  const view = getMonitorStatusView(status ?? undefined);
  return (
    <span className={cn("flex items-center gap-1.5 text-sm font-medium", view?.cardColor ?? "text-muted-foreground")}>
      <StatusDot />
      <span>{view ? view.name(t) : t("monitor_groups.nothing_running")}</span>
    </span>
  );
};

export default GroupStatus;
