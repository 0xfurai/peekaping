import { useQuery } from "@tanstack/react-query";
import { AlertTriangle, Minus, Pause } from "lucide-react";
import { Link } from "react-router-dom";
import type { MonitorModelLocation, MonitorMonitorResponseDto } from "@/api";
import { getMonitorsByIdStatsUptimeOptions } from "@/api/@tanstack/react-query.gen";
import { Tooltip, TooltipContent, TooltipTrigger } from "@/components/ui/tooltip";
import { useTimezone } from "@/context/timezone-context";
import { useLocalizedTranslation } from "@/hooks/useTranslation";
import { useWorkspacePath } from "@/hooks/useWorkspacePath";
import { formatDateToTimezone } from "@/lib/formatDateToTimezone";
import { cn } from "@/lib/utils";
import { monitorStatusOf } from "../locations";
import { getMonitorStatusView } from "./monitor-status";
import { isStale } from "./stale-marker";

function TileReadings({ id, latest }: { id: string; latest?: MonitorModelLocation }) {
  const { timezone } = useTimezone();
  const { t } = useLocalizedTranslation();
  const { data } = useQuery(getMonitorsByIdStatsUptimeOptions({ path: { id } }));
  const uptime = data?.data?.["24h"];
  const noData = t("common.no_data");
  return (
    <>
      <div>
        {t("monitors.view.locations.response_time")}: {latest?.last_ping == null ? noData : `${latest.last_ping} ${t("timezone.ms")}`}
      </div>
      <div>
        {t("bars.time")}: {latest?.last_heartbeat_at ? formatDateToTimezone(latest.last_heartbeat_at, timezone) : noData}
      </div>
      <div>
        {t("timezone.uptime")} ({t("monitors.view.stats.last_24_hours")}):{" "}
        {uptime == null ? noData : `${uptime.toLocaleString()} %`}
      </div>
    </>
  );
}

export default function MonitorTile({ monitor }: { monitor: MonitorMonitorResponseDto }) {
  const { t } = useLocalizedTranslation();
  const { timezone } = useTimezone();
  const workspacePath = useWorkspacePath();
  const locations = monitor.locations ?? [];
  const latest = locations.reduce<MonitorModelLocation | undefined>((last, probe) => {
    if (!probe.last_heartbeat_at) return last;
    return !last?.last_heartbeat_at || Date.parse(probe.last_heartbeat_at) > Date.parse(last.last_heartbeat_at)
      ? probe
      : last;
  }, undefined);
  const status = locations.length > 1 && locations.some((probe) => probe.status != null)
    ? monitorStatusOf(locations, monitor.location_rule, monitor.location_threshold)
    : locations[0]?.status;
  const view = getMonitorStatusView(status ?? undefined);
  const paused = monitor.active === false || monitor.type_disabled || monitor.over_limit;
  const stale = !paused && monitor.stale_since && isStale(monitor.stale_since, latest?.last_heartbeat_at ?? undefined)
    ? t("monitors.stale.not_checked_since", { time: formatDateToTimezone(monitor.stale_since, timezone) })
    : undefined;
  const noData = t("common.no_data");
  const label = paused ? t("monitors.view.status.paused") : view?.name(t) ?? noData;
  const Icon = paused ? Pause : view?.icon ?? Minus;

  return (
    <Tooltip>
      <TooltipTrigger asChild>
        <Link
          to={workspacePath(`/monitors/${monitor.id}`)}
          aria-label={[monitor.name, label, stale].filter(Boolean).join(", ")}
          className={cn(
            "relative grid size-12 place-items-center rounded-md text-black hover:brightness-110 focus-visible:ring-2 focus-visible:ring-ring",
            paused ? "bg-status-paused" : view?.tileColor ?? "bg-muted text-muted-foreground"
          )}
        >
          <Icon aria-hidden />
          {stale && <AlertTriangle aria-hidden className="absolute top-0 right-0 size-4 rounded bg-amber-300 text-black" />}
        </Link>
      </TooltipTrigger>
      <TooltipContent sideOffset={4} className="max-w-xs break-words">
        <strong>{monitor.name}</strong>
        <div>{label}</div>
        {stale && <div>{stale}</div>}
        <TileReadings id={monitor.id} latest={latest} />
      </TooltipContent>
    </Tooltip>
  );
}
