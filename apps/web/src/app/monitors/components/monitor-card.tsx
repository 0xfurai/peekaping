import type { MonitorMonitorResponseDto } from "@/api";
import { Badge } from "@/components/ui/badge";
import { StatusDot } from "@/components/status-dot";
import { useNavigate } from "react-router-dom";
import { AlertTriangle, ChevronRight } from "lucide-react";
import BarHistory from "@/components/bars";
import { useQuery } from "@tanstack/react-query";
import { useMemo } from "react";
import { getMonitorsByIdHeartbeatsOptions } from "@/api/@tanstack/react-query.gen";
import { useLocalizedTranslation } from "@/hooks/useTranslation";
import { cn } from "@/lib/utils";
import StaleMarker from "./stale-marker";
import { getMonitorStatusView } from "./monitor-status";
import { useWorkspacePath } from "@/hooks/useWorkspacePath";
import { monitorTypeDisabledReason } from "../monitor-types/disabled";
import { formatMonitorTarget } from "../monitor-types/registry";
import { parseMonitorConfig } from "../monitor-types/monitor-target";

interface MonitorCardProps {
  monitor: MonitorMonitorResponseDto;
  // The names of the probes the monitor runs on. Left out when the install has no remote probe.
  probes?: { id: string; name: string }[];
  // The ids of those probes that don't run the monitor's type, so that none of them checks it
  unsupportedProbeIds?: string[];
  // The handle to reorder the card with, in the list that can be reordered
  dragHandle?: React.ReactNode;
}

const MonitorCard = ({ monitor, probes, unsupportedProbeIds, dragHandle }: MonitorCardProps) => {
  const navigate = useNavigate();
  const workspacePath = useWorkspacePath();
  const { t } = useLocalizedTranslation();
  // The install turned the monitor's type off: it shows as paused whatever its own setting is,
  // since nothing checks it, and says why
  const typeDisabled = monitor.type_disabled === true;
  // So does a monitor past its workspace's limit of active monitors, which nothing checks either
  const overLimit = monitor.over_limit === true;
  const paused = monitor.active === false || typeDisabled || overLimit;
  // What the monitor checks, as its page header shows it, so monitors of one type can be told apart
  const target = useMemo(
    () => formatMonitorTarget(monitor.type, parseMonitorConfig(monitor.config)),
    [monitor.type, monitor.config]
  );

  const { data: heartbeats } = useQuery({
    ...getMonitorsByIdHeartbeatsOptions({
      path: {
        id: monitor.id!,
      },
      query: {
        limit: 50,
        reverse: true,
      },
    }),
    enabled: !!monitor.id,
  });

  const lastHeartbeat = heartbeats?.data?.[heartbeats.data.length - 1];
  const statusView = getMonitorStatusView(lastHeartbeat?.status);
  const statusColor = paused ? "text-status-paused" : statusView?.cardColor;

  return (
    // A row of the panel its list draws around it; the rule above it separates it from the last one
    <div
      className="group/row cursor-pointer border-t px-5 py-3.5 transition-colors hover:bg-accent/50"
      onClick={() => navigate(workspacePath(`/monitors/${monitor.id}`))}
      data-testid="monitor-card"
    >
      <div className="flex flex-col gap-x-6 gap-y-2 md:flex-row md:items-center">
        <div className="flex min-w-0 flex-1 items-center gap-3">
          {dragHandle && <div className="-mx-1">{dragHandle}</div>}
          <StatusDot className={statusColor ?? "text-muted-foreground"} />
          <div className="min-w-0 flex-1">
            <div className="flex flex-wrap items-center gap-x-2 gap-y-1">
              <h3 className="min-w-0 truncate font-medium">
                {monitor.icon && <bdi aria-hidden="true" className="me-2">{monitor.icon}</bdi>}
                {monitor.name}
              </h3>
              {probes?.map(({ id, name }) => {
                const unsupported = !!unsupportedProbeIds?.includes(id);
                const unsupportedText = t("probes.monitor_probe_unsupported", { name, type: monitor.type });
                return (
                  <Badge
                    key={id}
                    variant="outline"
                    className={cn(
                      "px-1.5 py-0 text-[11px] font-normal text-muted-foreground",
                      unsupported && "border-amber-500 text-amber-500"
                    )}
                    title={unsupported ? unsupportedText : t("probes.monitor_probe", { name })}
                    data-testid="monitor-probe-badge"
                    data-unsupported={unsupported || undefined}
                  >
                    {unsupported && <AlertTriangle className="w-3 h-3" aria-hidden />}
                    {name}
                    {/* The tooltip needs a pointer: screen readers, and keyboard users on the card's link, read this */}
                    {unsupported && <span className="sr-only">{unsupportedText}</span>}
                  </Badge>
                );
              })}
            </div>
            <div className="mt-0.5 flex min-w-0 items-center gap-1.5 text-sm text-muted-foreground">
              {(paused || statusView) && (
                <span className={cn("shrink-0 font-medium", statusColor)}>
                  {paused ? t("monitors.view.status.paused") : statusView?.name(t)}
                </span>
              )}
              {(paused || statusView) && <span aria-hidden>·</span>}
              <span className="shrink-0">{monitor.type}</span>
              {target && <span aria-hidden>·</span>}
              {/* Plain text, not a link: a click anywhere on the card opens the monitor.
                  contain-inline-size keeps a long target from widening the card, so it is cut short instead */}
              {target && (
                <p
                  className="flex-1 truncate contain-inline-size"
                  title={target.label}
                  data-testid="monitor-target"
                >
                  {target.label}
                </p>
              )}
            </div>
            {typeDisabled && (
              <p className="mt-1 text-xs text-amber-500" data-testid="monitor-type-disabled">
                {monitorTypeDisabledReason(t, monitor.type ?? "")}
              </p>
            )}
            {overLimit && (
              <p className="mt-1 text-xs text-amber-500" data-testid="monitor-over-limit">
                {t("monitors.over_limit")}
              </p>
            )}
            {!paused && (
              <StaleMarker
                className="mt-1"
                staleSince={monitor.stale_since}
                lastHeartbeatTime={lastHeartbeat?.time}
              />
            )}
          </div>
        </div>

        <div className="flex shrink-0 items-center gap-4 pl-7 md:pl-0">
          <div className={cn("min-w-0 flex-1 md:w-52 md:flex-none lg:w-64", paused && "opacity-40")}>
            <BarHistory
              segmentWidth={3}
              gap={3}
              barHeight={24}
              borderRadius={3}
              data={heartbeats?.data || []}
              tooltip={false}
            />
          </div>
          <span className="flex w-20 flex-col items-end text-sm leading-tight tabular-nums">
            {/* A check that failed has no response time to show */}
            {!paused && lastHeartbeat?.status === 1 && (
              <span title={t("monitors.view.locations.response_time")}>
                {lastHeartbeat.ping} {t("timezone.ms")}
              </span>
            )}
            <span
              className="text-xs text-muted-foreground"
              title={`${t("monitors.card.check_interval")} ${monitor.interval}s`}
            >
              <span className="sr-only">{t("monitors.card.check_interval")}</span>
              {monitor.interval}s
            </span>
          </span>
          <ChevronRight
            className="-mr-1 hidden size-4 text-muted-foreground/50 transition-transform group-hover/row:translate-x-0.5 group-hover/row:text-foreground md:block"
            aria-hidden
          />
        </div>
      </div>
    </div>
  );
};

export default MonitorCard;
