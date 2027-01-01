import { CheckCircle, Clock, Wrench, XCircle, type LucideIcon } from "lucide-react";

export interface MonitorStatusView {
  name: (t: (key: string) => string) => string;
  icon: LucideIcon;
  cardColor: string;
  tileColor: string;
  pageColor: string;
}

// Colours are complete class names because Tailwind only picks up literals.
// Names are literal t() calls because i18n:parse deletes any key it can't find in one.
// Paused isn't here: the monitor decides it, not its latest heartbeat.
const monitorStatusViews: Partial<Record<number, MonitorStatusView>> = {
  0: {
    name: (t) => t("monitors.view.status.down"),
    icon: XCircle,
    cardColor: "text-status-down",
    tileColor: "bg-status-down",
    pageColor: "text-status-down",
  },
  1: {
    name: (t) => t("monitors.view.status.up"),
    icon: CheckCircle,
    cardColor: "text-status-up",
    tileColor: "bg-status-up",
    pageColor: "text-status-up",
  },
  2: {
    name: (t) => t("monitors.view.status.pending"),
    icon: Clock,
    cardColor: "text-status-pending",
    tileColor: "bg-status-pending",
    pageColor: "text-status-pending",
  },
  3: {
    name: (t) => t("monitors.view.status.maintenance"),
    icon: Wrench,
    cardColor: "text-status-maintenance",
    tileColor: "bg-status-maintenance",
    pageColor: "text-status-maintenance",
  },
};

// getMonitorStatusView returns undefined for a missing or unknown status
export function getMonitorStatusView(
  status?: number
): MonitorStatusView | undefined {
  return status === undefined ? undefined : monitorStatusViews[status];
}
