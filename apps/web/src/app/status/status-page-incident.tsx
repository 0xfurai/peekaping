import { AlertTriangle, Info, OctagonAlert } from "lucide-react";
import type { StatusPagePublicIncidentDto } from "@/api/types.gen";
import { useTimezone } from "@/context/timezone-context";
import { useLocalizedTranslation } from "@/hooks/useTranslation";
import { formatDateToTimezone } from "@/lib/formatDateToTimezone";
import { cn } from "@/lib/utils";

const LOOKS = {
  info: { Icon: Info, icon: "text-status-maintenance", border: "border-status-maintenance/40" },
  warning: { Icon: AlertTriangle, icon: "text-status-pending", border: "border-status-pending/40" },
  critical: { Icon: OctagonAlert, icon: "text-status-down", border: "border-status-down/40" },
};

// An open incident of a public status page. Its text is plain, never markup.
export const StatusPageIncidentNotice = ({ incident }: { incident: StatusPagePublicIncidentDto }) => {
  const { t } = useLocalizedTranslation();
  const { timezone } = useTimezone();
  const { Icon, icon, border } = LOOKS[incident.severity];

  return (
    <article
      className={cn("status-page-incident flex gap-3 rounded-2xl border bg-card p-5 shadow-panel text-left", border)}
      data-testid="status-page-incident"
      data-severity={incident.severity}
    >
      <Icon className={cn("mt-1 h-5 w-5 shrink-0", icon)} aria-label={t(`status_pages.incidents.severity_${incident.severity}`)} />
      <div className="min-w-0 space-y-1">
        <h2 className="break-words font-semibold">{incident.title}</h2>
        {incident.message && <p className="whitespace-pre-line break-words text-sm">{incident.message}</p>}
        <p className="text-xs text-muted-foreground">
          {t("status_pages.incidents.posted", { time: formatDateToTimezone(incident.created_at, timezone) })}
          {incident.updated_at !== incident.created_at &&
            ` · ${t("status_pages.incidents.updated", { time: formatDateToTimezone(incident.updated_at, timezone) })}`}
        </p>
      </div>
    </article>
  );
};
