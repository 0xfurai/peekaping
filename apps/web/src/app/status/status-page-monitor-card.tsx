import type { ReactNode } from "react";
import type {
  StatusPageMonitorWithHeartbeatsAndUptimeDto,
  StatusPagePublicHeartbeatDto,
} from "@/api/types.gen";
import BarHistory from "@/components/bars";
import { NoData } from "@/components/no-data";
import { StatusDot } from "@/components/status-dot";
import { useLocalizedTranslation } from "@/hooks/useTranslation";
import { cn } from "@/lib/utils";
import { getMonitorStatusView } from "../monitors/components/monitor-status";
import {
  NOT_MONITORED,
  hasPublicLocations,
  isPublicMonitorChecked,
  publicMonitorStatus,
  statusShownFor,
} from "./public-status";

// The colour a status has on the page. A monitor that isn't checked, or a status the page doesn't
// know, is muted.
const statusColor = (status: number | undefined) =>
  status === NOT_MONITORED
    ? "text-muted-foreground"
    : getMonitorStatusView(status)?.pageColor ?? "text-muted-foreground";

export const StatusIcon = ({ status }: { status: number }) => <StatusDot large className={statusColor(status)} />;

// The bars of a monitor's past heartbeats. A monitor that isn't checked keeps them, dimmed: they
// are history, not its state.
const HistoryBars = ({
  heartbeats,
  dimmed,
}: {
  heartbeats: StatusPagePublicHeartbeatDto[];
  dimmed: boolean;
}) => (
  <div
    className={cn("w-full", dimmed && "opacity-50")}
    data-testid="status-page-history"
  >
    <BarHistory
      data={heartbeats}
      segmentWidth={5}
      gap={2}
      barHeight={28}
      stretch
      borderRadius={2}
      tooltip={false}
    />
  </div>
);

// The 24 hour uptime badge: a dash with a "No data" tooltip when the monitor or location had no
// heartbeats in the period
const UptimeBadge = ({ uptime }: { uptime: number | null | undefined }) => (
  <span
    className="text-sm tabular-nums text-muted-foreground"
    data-testid="status-page-uptime"
  >
    {uptime == null ? (
      <>
        24h <NoData />
      </>
    ) : (
      `24h ${uptime.toFixed(2)}%`
    )}
  </span>
);

const StatusWord = ({ status, testId, children }: { status: number; testId: string; children: ReactNode }) => (
  <span className={cn("flex items-center gap-1.5 text-sm font-medium", statusColor(status))}>
    <StatusDot />
    <span data-testid={testId}>{children}</span>
  </span>
);

// One monitor of a public status page
export const StatusPageMonitorCard = ({
  monitor,
}: {
  monitor: StatusPageMonitorWithHeartbeatsAndUptimeDto;
}) => {
  const { t } = useLocalizedTranslation();
  const checked = isPublicMonitorChecked(monitor);
  const monitorStatus = statusShownFor(monitor, publicMonitorStatus(monitor));

  const getStatusText = (status: number) => {
    switch (status) {
      case 1:
        return t("status.messages.operational");
      case 0:
        return t("status.messages.down");
      case 2:
        return t("monitors.view.status.pending");
      case 3:
        return t("status.messages.maintenance");
      case NOT_MONITORED:
        return t("status.messages.not_monitored");
      default:
        return t("status.messages.unknown");
    }
  };

  return (
    // A row of the panel its section draws around it
    <div className="status-page-monitor space-y-3 px-5 py-4" data-testid="status-page-monitor">
      <div className="flex items-center justify-between gap-3">
        <h3 className="min-w-0 break-words text-left font-medium">
          {monitor.icon && <bdi aria-hidden="true" className="me-2">{monitor.icon}</bdi>}
          {monitor.name}
        </h3>
        <div className="flex shrink-0 items-center gap-4">
          <UptimeBadge uptime={monitor.uptime_24h} />
          <StatusWord status={monitorStatus || 0} testId="status-page-monitor-status">
            {getStatusText(monitorStatus || 0)}
          </StatusWord>
        </div>
      </div>

      {/* One row for each location, when the page shows them */}
      {hasPublicLocations(monitor) && (
        <div className="w-full space-y-3">
          {monitor.locations?.map((location, index) => (
            <div
              // Probe names aren't unique, and a location names no probe id
              key={index}
              className="space-y-1"
              data-testid="status-page-location"
            >
              <div className="flex justify-between items-center gap-2">
                <span
                  className="text-sm font-medium"
                  data-testid="status-page-location-name"
                >
                  {location.name}
                </span>
                <div className="flex items-center gap-2">
                  <UptimeBadge uptime={location.uptime_24h} />
                  <StatusWord
                    status={statusShownFor(monitor, location.status)}
                    testId="status-page-location-status"
                  >
                    {getStatusText(
                      statusShownFor(monitor, location.status)
                    )}
                  </StatusWord>
                </div>
              </div>
              {location.heartbeats &&
                location.heartbeats.length > 0 && (
                  <HistoryBars
                    heartbeats={location.heartbeats}
                    dimmed={!checked}
                  />
                )}
            </div>
          ))}
        </div>
      )}

      {/* Heartbeats Section - Only show if there are heartbeats */}
      {!hasPublicLocations(monitor) &&
        monitor.heartbeats &&
        monitor.heartbeats.length > 0 && (
          <HistoryBars
            heartbeats={monitor.heartbeats}
            dimmed={!checked}
          />
        )}
    </div>
  );
};
