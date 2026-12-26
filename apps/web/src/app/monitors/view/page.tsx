import {
  type HeartbeatModel,
  type UtilsApiResponseMonitorMonitorResponseDto,
} from "@/api";
import {
  deleteMonitorsByIdMutation,
  getMonitorsByIdHeartbeatsInfiniteQueryKey,
  getMonitorsByIdHeartbeatsOptions,
  getMonitorsByIdOptions,
  getMonitorsByIdQueryKey,
  getMonitorsByIdStatsUptimeOptions,
  getMonitorsByIdStatsUptimeQueryKey,
  getMonitorsByIdTlsOptions,
  getMonitorsInfiniteQueryKey,
  getProbesQueryKey,
  patchMonitorsByIdMutation,
  postMonitorsByIdResetMutation,
} from "@/api/@tanstack/react-query.gen";
import { Chart } from "@/components/app-chart-example";
import BarHistory from "@/components/bars";
import {
  AlertDialog,
  AlertDialogAction,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogFooter,
  AlertDialogHeader,
  AlertDialogTitle,
} from "@/components/ui/alert-dialog";
import { StatusDot } from "@/components/status-dot";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import { useSocketRoom } from "@/context/websocket-context";
import { heartbeatEvent, monitorRoom } from "@/lib/socket-rooms";
import Layout from "@/layout";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import {
  Copy,
  Edit,
  Loader2,
  Pause,
  PlayIcon,
  RotateCcw,
  Trash,
  Shield,
  AlertTriangle,
} from "lucide-react";
import { useEffect, useMemo, useRef, useState } from "react";
import { useNavigate, useParams } from "react-router-dom";
import { toast } from "sonner";
import { cn, commonMutationErrorHandler } from "@/lib/utils";
import { showLimitReached } from "@/lib/limit-errors";
import ImportantNotificationsList from "../components/important-notifications-list";
import dayjs from "dayjs";
import { useLocalizedTranslation } from "@/hooks/useTranslation";
import { useProbes } from "@/hooks/useProbes";
import { formatMonitorTarget } from "../monitor-types/registry";
import { watchesDomain } from "../monitor-types/shared/domain-expiry-support";
import { monitorTypeDisabledReason } from "../monitor-types/disabled";
import { parseMonitorConfig } from "../monitor-types/monitor-target";
import StaleMarker from "../components/stale-marker";
import { getMonitorStatusView } from "../components/monitor-status";
import { currentStatus, hasLocations, heartbeatsOfProbe, instanceToLookUp, monitorStatusOf, sortLocations } from "../locations";
import DomainCard from "./domain-card";
import LocationsSection from "./locations-section";
import ManualStatus from "./manual-status";
import { NoData } from "@/components/no-data";
import { useTimezone } from "@/context/timezone-context";
import { formatDateToTimezone } from "@/lib/formatDateToTimezone";
import { useWorkspacePath } from "@/hooks/useWorkspacePath";

function formatDuration(ms: number, t: (key: string) => string): string {
  // Handle negative durations (clock skew) by returning empty string
  if (ms <= 0) {
    return "";
  }

  const d = dayjs.duration(ms);

  const parts: string[] = [];

  if (d.days()) parts.push(`${d.days()}d`);
  if (d.hours()) parts.push(`${d.hours()}h`);
  if (d.minutes()) parts.push(`${d.minutes()}m`);

  if (parts.length === 0) {
    return "";
  }

  return t("monitors.view.for") + " " + parts.join(" ");
}

// TLS response types based on the backend certificate model
interface CertificateInfo {
  subject: string;
  issuer: string;
  fingerprint: string;
  fingerprint256: string;
  serialNumber: string;
  validFrom: string;
  validTo: string;
  daysRemaining: number;
  certType: string;
  validFor?: string[];
  signatureAlgorithm: string;
  publicKeyAlgorithm: string;
  keySize?: number;
  version: number;
}

interface TLSInfo {
  valid: boolean;
  certInfo?: CertificateInfo;
}

const DAY_MS = 24 * 60 * 60 * 1000;

// The columns of the cards on top, by how many of the certificate and the domain join the other three.
// An odd number leaves the first card a row of its own where there are two columns.
const CARD_COLUMNS = [
  "max-sm:*:first:col-span-2 sm:grid-cols-3",
  "lg:grid-cols-4",
  "max-xl:*:first:col-span-2 xl:grid-cols-5",
];

const MonitorPageContent = () => {
  const { id } = useParams();
  const navigate = useNavigate();
  const workspacePath = useWorkspacePath();
  const { t } = useLocalizedTranslation();
  const { timezone } = useTimezone();
  const queryClient = useQueryClient();
  const { probeNames, unsupportedProbeIds, instanceHostnames, isPending: probesPending } = useProbes();

  // Read by the heartbeat handler, which must not resubscribe when the probes load
  const probesRef = useRef({ instanceHostnames, probesPending });
  probesRef.current = { instanceHostnames, probesPending };
  // The instance ids a live heartbeat already refreshed the probes list for
  const askedInstanceIds = useRef(new Set<string>());

  const [showConfirmDelete, setShowConfirmDelete] = useState(false);
  const [showConfirmPause, setShowConfirmPause] = useState(false);
  const [showConfirmReset, setShowConfirmReset] = useState(false);
  const [showAllChecks, setShowAllChecks] = useState(false);

  const [heartbeatData, setHeartbeatData] = useState<HeartbeatModel[]>([]);
  // The heartbeats of every location that arrived since the page loaded, for a monitor on more
  // than one probe. Each location's bar adds its own to the ones it fetched.
  const [liveHeartbeats, setLiveHeartbeats] = useState<HeartbeatModel[]>([]);

  const { data, error, isLoading } = useQuery({
    ...getMonitorsByIdOptions({
      path: {
        id: id!,
      },
    }),
    enabled: !!id,
    // A location's probe goes offline and online without a heartbeat to say so
    refetchInterval: (query) =>
      hasLocations(query.state.data?.data?.locations) ? 30 * 1000 : false,
  });

  const monitor = data?.data;
  // The install turned the monitor's type off: nothing checks it, whatever its own setting is, so
  // it reads as paused and can be neither paused nor resumed until the type is back on
  const typeDisabled = monitor?.type_disabled === true;
  // A monitor past its workspace's limit of active monitors isn't checked either, so it reads as
  // paused; it can still be paused, which is how the owner chooses the monitors that stay
  const overLimit = monitor?.over_limit === true;
  const running = !!monitor?.active && !typeDisabled && !overLimit;
  const pausable = !!monitor?.active && !typeDisabled;
  const typeDisabledReason = typeDisabled ? monitorTypeDisabledReason(t, monitor?.type ?? "") : undefined;
  const locations = useMemo(() => sortLocations(monitor?.locations ?? []), [monitor?.locations]);
  const showLocations = hasLocations(locations);
  // Parsed once here, since the page re-renders on every heartbeat
  const config = useMemo(
    () => parseMonitorConfig(monitor?.config),
    [monitor?.config]
  );
  const monitorTarget = useMemo(
    () => formatMonitorTarget(monitor?.type, config),
    [monitor?.type, config]
  );

  const hasCertCheckExpire = useMemo(() => {
    const monitorType = monitor?.type?.toLowerCase();
    if (!monitorType?.startsWith("http") && monitorType !== "smtp") return false;
    return config.check_cert_expiry === true;
  }, [monitor?.type, config]);

  const showDomain = monitor?.domain_expiry_notification === true && watchesDomain(monitor.type);

  // Fetch TLS info for HTTP and SMTP monitors using React Query
  // Only fetch when certificate expiry checking is enabled
  const { data: tlsData, isLoading: tlsLoading } = useQuery({
    ...getMonitorsByIdTlsOptions({
      path: {
        id: id!,
      },
    }),
    enabled: !!id && hasCertCheckExpire,
  });

  // Transform TLS data to match the expected format
  const tlsInfo = useMemo(() => {
    if (!tlsData?.data) return null;

    // The API returns the TLS info as a generic object, so we need to type it properly
    const tlsInfoData = tlsData.data as TLSInfo;

    if (!tlsInfoData || typeof tlsInfoData !== "object") return null;

    return {
      valid: tlsInfoData.valid,
      certInfo: tlsInfoData.certInfo
        ? {
            subject: tlsInfoData.certInfo.subject,
            issuer: tlsInfoData.certInfo.issuer,
            validTo: tlsInfoData.certInfo.validTo,
            daysRemaining: tlsInfoData.certInfo.daysRemaining,
          }
        : undefined,
    };
  }, [tlsData]);

  const deleteMutation = useMutation({
    ...deleteMonitorsByIdMutation({
      path: {
        id: id!,
      },
    }),
    onSuccess: () => {
      console.log("deleted");
      toast.success(t("monitors.toasts.deleted"));
      queryClient.invalidateQueries({
        queryKey: getMonitorsInfiniteQueryKey(),
      });
      navigate(workspacePath("/monitors"));
    },
    onError: commonMutationErrorHandler("Failed to delete monitor"),
  });

  const pauseMutation = useMutation({
    ...patchMonitorsByIdMutation(),
    onSuccess: (res) => {
      toast.success(!res.data?.active ? t("monitors.toasts.paused") : t("monitors.toasts.resumed"));
      setShowConfirmPause(false);

      queryClient.setQueryData(
        getMonitorsByIdQueryKey({
          path: {
            id: id!,
          },
        }),
        (oldData: UtilsApiResponseMonitorMonitorResponseDto) => {
          if (!oldData) return oldData;
          return {
            ...oldData,
            data: {
              ...oldData.data,
              active: res.data?.active,
            },
          };
        }
      );
    },
    // Resuming one in a workspace with as many active monitors as its limit is refused
    onError: showLimitReached(t, commonMutationErrorHandler("Failed to pause monitor")),
  });

  const { data: heartbeatsResponse } = useQuery({
    ...getMonitorsByIdHeartbeatsOptions({
      path: {
        id: id!,
      },
      query: {
        limit: 150,
        reverse: true,
      },
    }),
    staleTime: 0,
    enabled: !!id,
    refetchOnMount: true,
  });

  useEffect(() => {
    if (heartbeatsResponse?.data) {
      setHeartbeatData(heartbeatsResponse.data!);
    }
  }, [heartbeatsResponse]);

  const handleDelete = () => {
    setShowConfirmDelete(true);
  };

  const lastHeartbeat =
    heartbeatData?.length > 0 ? heartbeatData[heartbeatData.length - 1] : null;
  // A monitor on several probes is judged from its locations by its location rule, not from
  // whichever heartbeat came last
  const lastStatusView = getMonitorStatusView(
    showLocations
      ? monitorStatusOf(
          locations.map((location) => ({
            online: location.online,
            status: currentStatus(location, heartbeatsOfProbe(liveHeartbeats, location.probe_id)),
          })),
          monitor?.location_rule ?? "any",
          monitor?.location_threshold
        )
      : lastHeartbeat?.status
  );

  const { data: stats, refetch: refetchUptimeStats } = useQuery({
    ...getMonitorsByIdStatsUptimeOptions({
      path: {
        id: id!,
      },
    }),
  });

  const {
    data: lastImportantHeartbeatData,
    refetch: refetchLastImportantHeartbeat,
  } = useQuery({
    ...getMonitorsByIdHeartbeatsOptions({
      path: { id: id! },
      query: {
        limit: 1,
        important: true,
        reverse: true,
      },
    }),
    enabled: !!id,
  });

  // The page joins the monitor's room once the heartbeats have loaded. The handler is read
  // through a ref, so a refetch that changes its callbacks does not leave and join the room again.
  const handleHeartbeat = (newHeartbeat: HeartbeatModel) => {
    // TODO: new heartbeats have different timestamp then from the api response
    setHeartbeatData((p) => [...p, newHeartbeat].slice(-150));
    setLiveHeartbeats((p) => [...p, newHeartbeat].slice(-1500));

    // A probe instance that started after the page loaded isn't in the probes list yet, so
    // refresh it to name the instance by its hostname. While the probes query is loading it
    // fetches the instance anyway.
    const { instanceHostnames: hostnames, probesPending: pending } = probesRef.current;
    const lookUp = pending
      ? null
      : instanceToLookUp(newHeartbeat.instance_id, hostnames, askedInstanceIds.current);
    if (lookUp) {
      askedInstanceIds.current.add(lookUp);
      queryClient.invalidateQueries({ queryKey: getProbesQueryKey() });
    }

    // If it's important, update the react-query cache for important heartbeats
    if (newHeartbeat.important) {
      const queryKey = getMonitorsByIdHeartbeatsInfiniteQueryKey({
        path: { id: id! },
        query: { important: true, limit: 20 },
      });

      queryClient.setQueryData(
        queryKey,
        (oldData: {
          pageParams: number[];
          pages: { data: HeartbeatModel[] | null }[];
        }) => {
          if (!oldData) {
            // If no data, create a new structure
            return {
              pageParams: [0],
              pages: [{ data: [newHeartbeat] }],
            };
          }

          // The API answers null, not an empty list, for a monitor with no important heartbeats yet
          const flat = oldData.pages.flatMap((page) => page.data ?? []);
          const filtered = flat.filter((hb) => hb.id !== newHeartbeat.id);
          const newData = [newHeartbeat, ...filtered];

          // convert array to pages by 20
          const pages = [];
          for (let i = 0; i < newData.length; i += 20) {
            pages.push({ data: newData.slice(i, i + 20) });
          }

          return {
            pageParams: oldData.pageParams,
            pages: pages,
          };
        }
      );
    }

    // The list of all checks reads its pages again. The match is exact, since the key of the
    // important heartbeats contains this one.
    queryClient.invalidateQueries({
      queryKey: getMonitorsByIdHeartbeatsInfiniteQueryKey({ path: { id: id! }, query: { limit: 20 } }),
      exact: true,
    });

    refetchUptimeStats();
    refetchLastImportantHeartbeat();
  };

  useSocketRoom(
    heartbeatsResponse && id ? monitorRoom(id) : null,
    heartbeatEvent(monitorRoom(id ?? "")),
    handleHeartbeat,
  );

  const dataStats = useMemo(() => {
    if (!stats) return [];
    return [
      {
        label: t("monitors.view.stats.last_24_hours"),
        value: stats.data?.["24h"],
      },
      {
        label: t("monitors.view.stats.last_7_days"),
        value: stats.data?.["7d"],
      },
      {
        label: t("monitors.view.stats.last_30_days"),
        value: stats.data?.["30d"],
      },
      {
        label: t("monitors.view.stats.last_365_days"),
        value: stats.data?.["365d"],
      },
    ];
  }, [stats, t]);

  const resetMutation = useMutation({
    ...postMonitorsByIdResetMutation({
      path: {
        id: id!,
      },
    }),
    onSuccess: () => {
      toast.success(t("monitors.toasts.reset_success"));
      setShowConfirmReset(false);

      queryClient.invalidateQueries({
        queryKey: getMonitorsByIdQueryKey({
          path: { id: id! },
        }),
      });

      queryClient.invalidateQueries({
        queryKey: getMonitorsByIdStatsUptimeQueryKey({
          path: { id: id! },
        }),
      });

      queryClient.invalidateQueries({
        predicate: (query) =>
          Array.isArray(query.queryKey) &&
          query.queryKey[0]?._id === "getMonitorsByIdStatsPoints" &&
          query.queryKey[0]?.path?.id === id,
      });

      queryClient.invalidateQueries({
        predicate: (query) =>
          Array.isArray(query.queryKey) &&
          query.queryKey[0]?._id === "getMonitorsByIdHeartbeats" &&
          query.queryKey[0]?.path?.id === id,
      });

      // Clear local heartbeat data
      setHeartbeatData([]);
      setLiveHeartbeats([]);
    },
    onError: commonMutationErrorHandler("Failed to reset monitor data"),
  });

  const lastImportantHeartbeat = lastImportantHeartbeatData?.data?.[0];
  const lastImportantHeartbeatTime = lastImportantHeartbeat?.time;
  const lastImportantHeartbeatDuration = lastImportantHeartbeatTime
    ? dayjs().diff(dayjs(lastImportantHeartbeatTime), "milliseconds")
    : 0;

  const lihText = formatDuration(lastImportantHeartbeatDuration, t);

  return (
    <Layout
      parent={{ title: t("navigation.monitors"), to: "/monitors" }}
      ownHeading
      pageName={t("monitors.title")}
      isLoading={isLoading}
      error={error && <div>Error: {error.message}</div>}
    >
      <div>
        <div className="flex items-start gap-4">
          <StatusDot
            large
            className={cn("mt-1", running ? lastStatusView?.pageColor ?? "text-muted-foreground" : "text-status-paused")}
          />
          <div className="min-w-0">
            <h1 className="text-3xl font-semibold tracking-tight break-words">{monitor?.name}</h1>
            <div className="mt-1 text-sm">
              <span className="text-sm text-muted-foreground mr-2">
                {monitor?.type}
                {monitorTarget ? ` ${t("monitors.view.monitor_for")}` : null}
              </span>
              {monitorTarget?.href ? (
                <a
                  href={monitorTarget.href}
                  className="text-foreground underline decoration-border underline-offset-4 hover:decoration-current break-words"
                  target="_blank"
                  rel="noopener noreferrer"
                >
                  {monitorTarget.label}
                </a>
              ) : monitorTarget ? (
                <span className="text-muted-foreground break-words">
                  {monitorTarget.label}
                </span>
              ) : null}
              {monitor?.upside_down && monitor.type !== "manual" && (
                <Badge variant="outline" className="ml-2" data-testid="monitor-upside-down">
                  {t("monitors.form.shared.upside_down.label")}
                </Badge>
              )}
              {/* A monitor on several probes lists them as locations below */}
              {monitor && !probesPending && !showLocations && (
                <div className="flex flex-wrap items-center gap-x-3 text-sm text-muted-foreground" data-testid="monitor-probe">
                  <span>{t("probes.monitor_probe", { name: probeNames(monitor.probe_ids)[0] })}</span>
                  {unsupportedProbeIds(monitor).length > 0 && (
                    <span className="flex items-center gap-1 text-amber-500" data-testid="monitor-probe-unsupported">
                      <AlertTriangle className="w-3 h-3 shrink-0" aria-hidden />
                      {t("probes.monitor_probe_unsupported", { name: probeNames(monitor.probe_ids)[0], type: monitor.type })}
                    </span>
                  )}
                </div>
              )}
            </div>
          </div>
        </div>

        <div className="mt-5 mb-6 flex flex-wrap items-center gap-1 border-b pb-3 [&>button:first-child]:-ml-2.5">
          <Button
            variant="ghost"
            size="sm"
            className="text-muted-foreground"
            disabled={pauseMutation.isPending || typeDisabled}
            title={typeDisabledReason}
            data-testid="monitor-pause-toggle"
            onClick={() => {
              if (monitor?.active) {
                setShowConfirmPause(true);
              } else {
                pauseMutation.mutate({
                  path: {
                    id: id!,
                  },
                  body: {
                    active: !monitor?.active,
                  },
                });
              }
            }}
          >
            {pausable ? (
              <>
                {pauseMutation.isPending ? (
                  <Loader2 className="animate-spin" />
                ) : (
                  <Pause />
                )}
                {t("monitors.view.buttons.pause")}
              </>
            ) : (
              <>
                {pauseMutation.isPending ? (
                  <Loader2 className="animate-spin" />
                ) : (
                  <PlayIcon />
                )}
                {t("monitors.view.buttons.resume")}
              </>
            )}
          </Button>
          <Button
            variant="ghost"
            size="sm"
            className="text-muted-foreground"
            onClick={() => navigate(workspacePath(`/monitors/${id}/edit`))}
          >
            <Edit />
            {t("monitors.view.buttons.edit")}
          </Button>
          <Button
            variant="ghost"
            size="sm"
            className="text-muted-foreground"
            disabled={typeDisabled}
            title={typeDisabledReason}
            onClick={() => {
              navigate(workspacePath("/monitors/new"), {
                state: {
                  cloneData: monitor,
                },
              });
            }}
          >
            <Copy />
            {t("monitors.view.buttons.clone")}
          </Button>
          <Button
            variant="ghost"
            size="sm"
            className="text-muted-foreground hover:text-destructive"
            disabled={resetMutation.isPending}
            onClick={() => setShowConfirmReset(true)}
          >
            {resetMutation.isPending ? (
              <Loader2 className="animate-spin" />
            ) : (
              <RotateCcw />
            )}
            {t("monitors.view.buttons.reset_data")}
          </Button>
          <Button
            variant="ghost"
            size="sm"
            className="text-muted-foreground hover:text-destructive"
            onClick={handleDelete}
          >
            <Trash />
            {t("monitors.view.buttons.delete")}
          </Button>
        </div>

        {typeDisabledReason && (
          <p className="mb-4 text-sm text-amber-500" data-testid="monitor-type-disabled">
            {typeDisabledReason}
          </p>
        )}
        {overLimit && (
          <p className="mb-4 text-sm text-amber-500" data-testid="monitor-over-limit">
            {t("monitors.over_limit")}
          </p>
        )}

        {monitor?.type === "manual" && <ManualStatus monitor={monitor} />}

        <div className="space-y-4">
          <div className={cn("grid grid-cols-2 gap-4", CARD_COLUMNS[Number(hasCertCheckExpire) + Number(showDomain)])}>
            <Card className="gap-1 px-5 py-4">
              <div className="text-sm text-muted-foreground">{t("monitors.view.current_status")}</div>
              {running ? (
                <div
                  className={cn(
                    "font-semibold text-2xl",
                    lastStatusView?.pageColor
                  )}
                >
                  {lastStatusView?.name(t)}
                </div>
              ) : (
                <div className="font-semibold text-2xl">{t("monitors.view.status.paused")}</div>
              )}

              {running && lastImportantHeartbeatDuration > 0 && (
                <div className="text-sm text-muted-foreground">{lihText}</div>
              )}
              {running && (
                <StaleMarker
                  staleSince={monitor?.stale_since}
                  lastHeartbeatTime={lastHeartbeat?.time}
                />
              )}
              {!running && lastHeartbeat?.time && (
                <div className="text-sm text-muted-foreground">
                  {formatDuration(
                    dayjs().diff(dayjs(lastHeartbeat?.time), "milliseconds"),
                    t
                  )}
                </div>
              )}
            </Card>

            <Card className="gap-1 px-4 sm:px-5 py-4">
              <div className="text-sm text-muted-foreground">{t("monitors.view.last_check")}</div>
              <div className="text-xl font-semibold sm:text-2xl tabular-nums">
                {lastHeartbeat?.time
                  ? formatDateToTimezone(lastHeartbeat.time, timezone, {
                      year: undefined,
                      month: undefined,
                      day: undefined,
                    })
                  : <NoData />}
              </div>
              {/* A time alone reads as today's, so an older check, such as a paused monitor's, shows its date */}
              {lastHeartbeat?.time && Date.now() - new Date(lastHeartbeat.time).getTime() > DAY_MS && (
                <div className="text-sm text-muted-foreground tabular-nums">
                  {formatDateToTimezone(lastHeartbeat.time, timezone, {
                    hour: undefined,
                    minute: undefined,
                    second: undefined,
                  })}
                </div>
              )}
              {lastHeartbeat?.status === 1 && (
                <div className="text-sm text-muted-foreground tabular-nums">
                  {lastHeartbeat.ping} {t("timezone.ms")}
                </div>
              )}
            </Card>

            <Card className="gap-1 px-5 py-4">
              <div className="text-sm text-muted-foreground">{t("monitors.view.check_every")}</div>
              <div className="text-2xl font-semibold tabular-nums">
                {monitor?.interval}{" "}
                <span className="text-base font-normal text-muted-foreground">{t("monitors.view.seconds")}</span>
              </div>
            </Card>

            {/* Certificate Information Card - Show for HTTPS and SMTP monitors */}
            {hasCertCheckExpire && (
              <Card className="gap-1 px-5 py-4">
                <div className="flex items-center gap-2 text-sm text-muted-foreground">
                  <Shield className="w-4 h-4" />
                  {t("monitors.view.certificate")}
                </div>
                {tlsLoading ? (
                  <div className="flex items-center gap-2 text-sm text-muted-foreground">
                    <Loader2 className="w-4 h-4 animate-spin" />
                    {t("common.loading")}
                  </div>
                ) : tlsInfo?.certInfo ? (
                  <div className="space-y-1">
                    <div
                      className={cn(
                        "font-semibold text-lg",
                        tlsInfo.certInfo.daysRemaining &&
                          tlsInfo.certInfo.daysRemaining > 30 &&
                          "text-status-up",
                        tlsInfo.certInfo.daysRemaining &&
                          tlsInfo.certInfo.daysRemaining <= 30 &&
                          tlsInfo.certInfo.daysRemaining > 7 &&
                          "text-status-pending",
                        tlsInfo.certInfo.daysRemaining &&
                          tlsInfo.certInfo.daysRemaining <= 7 &&
                          "text-status-down"
                      )}
                    >
                      {tlsInfo.certInfo.daysRemaining
                        ? `${tlsInfo.certInfo.daysRemaining} ${t("common.days")}`
                        : t("common.unknown")}
                    </div>
                    <div className="text-xs text-muted-foreground">
                      {tlsInfo.certInfo.validTo && (
                        <>
                          {t("common.expires")}{" "}
                          {dayjs(tlsInfo.certInfo.validTo).format(
                            "MMM D, YYYY"
                          )}
                        </>
                      )}
                    </div>
                    {tlsInfo.certInfo.daysRemaining &&
                      tlsInfo.certInfo.daysRemaining <= 30 && (
                        <div className="flex items-center gap-1 text-xs text-status-pending">
                          <AlertTriangle className="w-3 h-3" />
                          {t("monitors.view.expiring_soon")}
                        </div>
                      )}
                  </div>
                ) : (
                  <div className="text-sm text-muted-foreground">
                    {t("monitors.view.no_certificate_data")}
                  </div>
                )}
              </Card>
            )}

            {showDomain && id && <DomainCard monitorId={id} running={running} />}
          </div>

          <Card className="gap-3 px-5 py-4">
            {showLocations && id ? (
              <LocationsSection
                monitorId={id}
                monitorType={monitor?.type ?? ""}
                locations={locations}
                unsupportedProbeIds={monitor ? unsupportedProbeIds(monitor) : []}
                liveHeartbeats={liveHeartbeats}
                instanceHostnames={instanceHostnames}
              />
            ) : (
              <>
                <div className="text-sm text-muted-foreground">{t("monitors.view.live_status")}</div>
                <BarHistory barHeight={32} data={heartbeatData} instanceHostnames={instanceHostnames} />
              </>
            )}
          </Card>

          <Chart
            id={id!}
            locations={showLocations ? locations : undefined}
            slowResponseThresholdMs={
              monitor?.slow_response_mode === "fixed"
                ? monitor?.slow_response_threshold_ms ?? null
                : null
            }
          />

          <Card className="gap-4 pt-4 pb-5">
            <CardHeader className="px-5">
              <CardTitle>{t("probes.availability.title")}</CardTitle>
            </CardHeader>
            <CardContent className="px-0">
              <div className="grid grid-cols-2 gap-y-4 lg:grid-cols-4">
                {dataStats.map((item) => {
                  return (
                    <div
                      key={item.label}
                      className="flex flex-col gap-1.5 border-l px-5 first:border-l-0 max-lg:odd:border-l-0"
                    >
                      <span className="text-xs text-muted-foreground">
                        {item.label}
                      </span>
                      <span className="text-xl font-semibold leading-none tabular-nums sm:text-2xl">
                        {item.value == null ? (
                          <NoData />
                        ) : (
                          <>
                            {item.value.toLocaleString()}{" "}
                            <span className="text-sm font-normal text-muted-foreground">
                              %
                            </span>
                          </>
                        )}
                      </span>
                    </div>
                  );
                })}
              </div>
            </CardContent>
          </Card>
        </div>

        {id && (
          <ImportantNotificationsList
            monitorId={id}
            showAll={showAllChecks}
            onShowAllChange={setShowAllChecks}
            instanceHostnames={instanceHostnames}
          />
        )}
      </div>

      <AlertDialog open={showConfirmDelete}>
        <AlertDialogContent>
          <AlertDialogHeader>
            <AlertDialogTitle>{t("monitors.view.dialogs.delete.title")}</AlertDialogTitle>
            <AlertDialogDescription>
              {t("monitors.view.dialogs.delete.description")}
            </AlertDialogDescription>
          </AlertDialogHeader>
          <AlertDialogFooter>
            <AlertDialogCancel onClick={() => setShowConfirmDelete(false)}>
              {t("common.cancel")}
            </AlertDialogCancel>
            <AlertDialogAction
              onClick={() =>
                deleteMutation.mutate({
                  path: {
                    id: id!,
                  },
                })
              }
              disabled={deleteMutation.isPending}
            >
              {deleteMutation.isPending && <Loader2 className="animate-spin" />}
              {t("monitors.view.buttons.delete")}
            </AlertDialogAction>
          </AlertDialogFooter>
        </AlertDialogContent>
      </AlertDialog>

      <AlertDialog open={showConfirmPause}>
        <AlertDialogContent>
          <AlertDialogHeader>
            <AlertDialogTitle>{t("monitors.view.dialogs.pause.title")}</AlertDialogTitle>
            <AlertDialogDescription>
              {t("monitors.view.dialogs.pause.description")}
            </AlertDialogDescription>
          </AlertDialogHeader>

          <AlertDialogFooter>
            <AlertDialogCancel onClick={() => setShowConfirmPause(false)}>
              {t("common.cancel")}
            </AlertDialogCancel>
            <AlertDialogAction
              onClick={() =>
                pauseMutation.mutate({
                  path: {
                    id: id ?? "",
                  },
                  body: {
                    active: !data?.data?.active,
                  },
                })
              }
              disabled={pauseMutation.isPending}
            >
              {pauseMutation.isPending && <Loader2 className="animate-spin" />}
              {t("monitors.view.buttons.pause")}
            </AlertDialogAction>
          </AlertDialogFooter>
        </AlertDialogContent>
      </AlertDialog>

      <AlertDialog open={showConfirmReset}>
        <AlertDialogContent>
          <AlertDialogHeader>
            <AlertDialogTitle>{t("monitors.view.dialogs.reset.title")}</AlertDialogTitle>
            <AlertDialogDescription>
              {t("monitors.view.dialogs.reset.description")}
            </AlertDialogDescription>
          </AlertDialogHeader>

          <AlertDialogFooter>
            <AlertDialogCancel onClick={() => setShowConfirmReset(false)}>
              {t("common.cancel")}
            </AlertDialogCancel>
            <AlertDialogAction
              onClick={() =>
                resetMutation.mutate({
                  path: {
                    id: id!,
                  },
                })
              }
              disabled={resetMutation.isPending}
              className="bg-orange-600 hover:bg-orange-700"
            >
              {resetMutation.isPending && <Loader2 className="animate-spin" />}
              {t("monitors.view.buttons.reset_data")}
            </AlertDialogAction>
          </AlertDialogFooter>
        </AlertDialogContent>
      </AlertDialog>
    </Layout>
  );
};

// The route /monitors/:id keeps the page mounted when only the id changes, so its state would carry
// the previous monitor's heartbeats and dialogs over. Keyed by id, each monitor starts clean.
const MonitorPage = () => {
  const { id } = useParams();
  return <MonitorPageContent key={id} />;
};

export default MonitorPage;
