import { Activity, CheckCircle, Clock, MinusCircle, TrendingUp, XCircle } from "lucide-react";
import type {
  StatusPageMonitorWithHeartbeatsAndUptimeDto,
  StatusPagePublicHeartbeatDto,
} from "@/api/types.gen";
import BarHistory from "@/components/bars";
import { NoData } from "@/components/no-data";
import { Badge } from "@/components/ui/badge";
import { Card, CardContent } from "@/components/ui/card";
import { useLocalizedTranslation } from "@/hooks/useTranslation";
import { cn } from "@/lib/utils";
import {
  NOT_MONITORED,
  hasPublicLocations,
  isPublicMonitorChecked,
  publicMonitorStatus,
  statusShownFor,
} from "./public-status";

export const StatusIcon = ({ status }: { status: number }) => {
  switch (status) {
    case 1: // Up
      return <CheckCircle className="h-5 w-5 text-green-500" />;
    case 0: // Down
      return <XCircle className="h-5 w-5 text-red-500" />;
    case 2: // Pending, in the colour the monitor list gives it
      return <Clock className="h-5 w-5 text-orange-500" />;
    case 3: // Maintenance
      return <Clock className="h-5 w-5 text-blue-500" />;
    case NOT_MONITORED:
      return <MinusCircle className="h-5 w-5 text-gray-500" />;
    default:
      return <Activity className="h-5 w-5 text-gray-500" />;
  }
};

const getStatusVariant = (
  status: number | undefined
): "default" | "destructive" | "secondary" | "outline" => {
  switch (status) {
    case 1:
      return "default";
    case 0:
      return "destructive";
    case 3:
      return "secondary";
    default:
      return "outline";
  }
};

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
      segmentWidth={6}
      gap={2}
      barHeight={16}
      borderRadius={2}
      tooltip={false}
    />
  </div>
);

// The 24 hour uptime badge: a dash with a "No data" tooltip when the monitor or location had no
// heartbeats in the period
const UptimeBadge = ({ uptime }: { uptime: number | null | undefined }) => (
  <Badge
    variant="outline"
    className="flex items-center gap-1"
    data-testid="status-page-uptime"
  >
    <TrendingUp className="h-3 w-3" />
    {uptime == null ? (
      <>
        24h <NoData />
      </>
    ) : (
      `24h ${uptime.toFixed(2)}%`
    )}
  </Badge>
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
    <Card className="status-page-monitor" data-testid="status-page-monitor">
      <CardContent className="flex flex-col items-center justify-between gap-2 md:flex-row">
        <div className="flex justify-between items-center gap-2 w-full">
          <div className="flex items-center gap-2">
            <StatusIcon status={monitorStatus || 0} />
            <div>
              <h3 className="font-semibold">{monitor.name}</h3>
            </div>
          </div>

          <div className="flex items-center gap-2">
            <UptimeBadge uptime={monitor.uptime_24h} />

            <Badge
              variant={
                getStatusVariant(monitorStatus)
              }
              data-testid="status-page-monitor-status"
            >
              {getStatusText(monitorStatus || 0)}
            </Badge>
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
                    <Badge
                      variant={getStatusVariant(
                        statusShownFor(monitor, location.status)
                      )}
                      data-testid="status-page-location-status"
                    >
                      {getStatusText(
                        statusShownFor(monitor, location.status)
                      )}
                    </Badge>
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
      </CardContent>
    </Card>
  );
};
