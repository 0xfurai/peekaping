import { CircleDashed } from "lucide-react";
import { useLocalizedTranslation } from "@/hooks/useTranslation";
import { cn } from "@/lib/utils";
import { getMonitorStatusView } from "../monitor-status";

// A group's status. A group with no running monitor has none, which is never shown as Up.
const GroupStatus = ({ status }: { status: number | null }) => {
  const { t } = useLocalizedTranslation();
  const view = getMonitorStatusView(status ?? undefined);
  const Icon = view?.icon ?? CircleDashed;
  return (
    <span className={cn("flex items-center gap-1 text-sm font-semibold", view?.cardColor ?? "text-muted-foreground")}>
      <Icon className="w-4 h-4 shrink-0" aria-hidden />
      <span>{view ? view.name(t) : t("monitor_groups.nothing_running")}</span>
    </span>
  );
};

export default GroupStatus;
