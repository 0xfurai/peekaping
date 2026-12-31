import { type CSSProperties, useState, useEffect } from "react";
import { useParams } from "react-router-dom";
import { useQuery } from "@tanstack/react-query";
import {
  getStatusPagesSlugBySlugOptions,
  getStatusPagesSlugBySlugMonitorsOptions,
} from "@/api/@tanstack/react-query.gen";
import { Card, CardContent } from "@/components/ui/card";
import { Skeleton } from "@/components/ui/skeleton";
import { Alert, AlertDescription } from "@/components/ui/alert";
import { AlertCircle, RefreshCw } from "lucide-react";
import type { StatusPageMonitorWithHeartbeatsAndUptimeDto } from "@/api/types.gen";
import { bySection, isPublicMonitorChecked, publicMonitorStatus } from "../public-status";
import { StatusIcon, StatusPageMonitorCard } from "../status-page-monitor-card";
import { StatusPageIncidentNotice } from "../status-page-incident";
import { StatusPageUnavailable } from "../status-page-unavailable";
import { StatusPagePassword } from "../status-page-password";
import { isStatusPageUnavailable } from "@/lib/admin-workspaces";
import { useSettledError } from "@/hooks/useSettledError";
import { lockedStatusPage, savedUnlockToken } from "@/lib/status-page-lock";
import { ThemeToggle } from "../../../components/theme-toggle";
import { useLocalizedTranslation } from "@/hooks/useTranslation";

const PANEL = "divide-y overflow-hidden rounded-2xl border bg-card shadow-panel";

// The light over the page, in the colour of its overall status
const GLOW: Record<number, string> = {
  0: "color-mix(in oklab, var(--status-down) 20%, transparent)",
  1: "color-mix(in oklab, var(--status-up) 16%, transparent)",
  3: "color-mix(in oklab, var(--status-maintenance) 20%, transparent)",
};

const PublicStatusPage = ({ incomingSlug }: { incomingSlug?: string }) => {
  const params = useParams<{ slug: string }>();
  const slug = incomingSlug ?? params.slug;
  const { t } = useLocalizedTranslation();

  // The token of a page with a password, kept here too for a browser that blocks storage
  const [unlocked, setUnlocked] = useState<{ slug: string; token: string } | null>(null);
  const token = slug ? (unlocked?.slug === slug ? unlocked.token : savedUnlockToken(slug)) : null;
  const headers = token ? { headers: { "X-Status-Page-Token": token } } : {};

  const [refreshInterval, setRefreshInterval] = useState(30);
  const [countdown, setCountdown] = useState(refreshInterval);
  const [lastUpdated, setLastUpdated] = useState<Date>(new Date());

  const {
    data: statusPageData,
    isLoading: statusPageLoading,
    isPending,
    isFetched,
    error,
    refetch: refetchStatusPage,
  } = useQuery({
    ...getStatusPagesSlugBySlugOptions({
      ...headers,
      path: {
        slug: slug!,
      },
    }),
    enabled: !!slug,
  });
  const statusPageError = useSettledError(slug, { isPending, isFetched, error });

  const statusPage = statusPageData?.data;

  // Update refresh interval when status page data is loaded
  useEffect(() => {
    if (
      statusPage?.auto_refresh_interval &&
      statusPage.auto_refresh_interval > 0
    ) {
      setRefreshInterval(statusPage.auto_refresh_interval);
      setCountdown(statusPage.auto_refresh_interval);
    }
  }, [statusPage?.auto_refresh_interval]);

  // Public status pages carry their own title and icon; reflect them in the tab
  useEffect(() => {
    if (!statusPage?.published || !statusPage.title) return;

    document.title = statusPage.title;

    if (!statusPage.icon) return;

    let link = document.querySelector<HTMLLinkElement>("link[rel~='icon']");
    if (!link) {
      link = document.createElement("link");
      link.rel = "icon";
      document.head.appendChild(link);
    }
    link.href = statusPage.icon;
  }, [statusPage?.published, statusPage?.title, statusPage?.icon]);

  // Fetch monitors data with heartbeats and uptime for the status page
  const {
    data: monitorsData,
    isLoading: monitorsLoading,
    refetch: refetchMonitors,
  } = useQuery({
    ...getStatusPagesSlugBySlugMonitorsOptions({
      ...headers,
      path: {
        slug: slug!,
      },
    }),
    enabled: !!slug && !!statusPage,
  });

  const monitors = monitorsData?.data || [];
  const { outside, sections } = bySection(statusPage?.sections ?? [], monitors);
  // During an upgrade the server may still be the version before incidents
  const incidents = statusPage?.incidents ?? [];

  // Auto-refresh logic
  useEffect(() => {
    if (!slug || !statusPage) return;

    const interval = setInterval(() => {
      setCountdown((prev) => {
        if (prev <= 1) {
          // Time to refresh
          refetchStatusPage();
          refetchMonitors();
          setLastUpdated(new Date());
          return refreshInterval;
        }
        return prev - 1;
      });
    }, 1000);

    return () => clearInterval(interval);
  }, [slug, statusPage, refreshInterval, refetchStatusPage, refetchMonitors]);

  // Format countdown as MM:SS
  const formatCountdown = (seconds: number) => {
    const mins = Math.floor(seconds / 60);
    const secs = seconds % 60;
    return `${mins.toString().padStart(2, "0")}:${secs
      .toString()
      .padStart(2, "0")}`;
  };

  // Format last updated timestamp
  const formatLastUpdated = (date: Date) => {
    return date.toLocaleString("en-US", {
      year: "numeric",
      month: "2-digit",
      day: "2-digit",
      hour: "2-digit",
      minute: "2-digit",
      second: "2-digit",
      hour12: false,
    });
  };

  // Handle loading state
  if (statusPageLoading && !statusPageError) {
    return (
      <div className="min-h-screen bg-background p-4">
        <div className="max-w-4xl mx-auto">
          <div className="space-y-6">
            <Skeleton className="h-12 w-1/3" />
            <Skeleton className="h-6 w-1/2" />
            <div className="space-y-4">
              {Array.from({ length: 5 }, (_, i) => (
                <Skeleton key={i} className="h-20 w-full" />
              ))}
            </div>
          </div>
        </div>
      </div>
    );
  }

  // The page's workspace is suspended: a neutral notice, not an error
  if (isStatusPageUnavailable(statusPageError)) return <StatusPageUnavailable />;

  // The page has a password that the visitor hasn't entered, or that has changed since
  if (slug && lockedStatusPage(statusPageError))
    return <StatusPagePassword slug={slug} onUnlock={(token) => setUnlocked({ slug, token })} />;

  // Handle error state
  if (statusPageError) {
    return (
      <div className="min-h-screen bg-background p-4">
        <div className="max-w-4xl mx-auto">
          <Alert variant="destructive">
            <AlertCircle className="h-4 w-4" />
            <AlertDescription>
              {t("status.messages.status_page_not_found")}
            </AlertDescription>
          </Alert>
        </div>
      </div>
    );
  }

  // Check if status page exists and is published
  if (!statusPage || !statusPage.published) {
    return (
      <div className="min-h-screen bg-background p-4">
        <div className="max-w-4xl mx-auto">
          <Alert variant="destructive">
            <AlertCircle className="h-4 w-4" />
            <AlertDescription>
              {t("status.messages.status_page_not_found")}
            </AlertDescription>
          </Alert>
        </div>
      </div>
    );
  }

  const getOverallStatus = () => {
    // A monitor that isn't checked says nothing about the page's state, whatever its last status was
    const checked = monitors.filter(isPublicMonitorChecked);
    if (checked.length === 0)
      return { status: 1, text: t("status.messages.all_systems_operational") };

    // Pending isn't Down yet: a monitor that is retrying or hasn't been checked is no outage
    const hasDown = checked.some(
      (m: StatusPageMonitorWithHeartbeatsAndUptimeDto) =>
        publicMonitorStatus(m) === 0
    );
    const hasMaintenance = checked.some(
      (m: StatusPageMonitorWithHeartbeatsAndUptimeDto) =>
        publicMonitorStatus(m) === 3
    );

    if (hasDown) return { status: 0, text: t("status.messages.partial_system_outage") };
    if (hasMaintenance) return { status: 3, text: t("status.messages.under_maintenance") };
    return { status: 1, text: t("status.messages.all_systems_operational") };
  };

  const overallStatus = getOverallStatus();

  return (
    // The status-page-* classes are for the page's custom CSS (apps/docs/docs/status-pages.md)
    <div
      className="status-page page-glow min-h-screen bg-background text-foreground"
      style={{ "--page-glow": GLOW[overallStatus.status] } as CSSProperties}
    >
      {/* The server refuses CSS that loads anything. The element leaves with the page. */}
      {statusPage.custom_css && <style data-testid="status-page-custom-css">{statusPage.custom_css}</style>}
      <div className="mx-auto max-w-4xl px-4 pt-6 pb-8">
        <div className="mb-8">
          <header className="flex items-start justify-between gap-4">
            <div className="flex min-w-0 items-center gap-4">
              {statusPage.icon && (
                <img
                  src={statusPage.icon}
                  alt="Status Page Icon"
                  className="status-page-icon size-12 shrink-0"
                  onError={(e) => {
                    e.currentTarget.style.display = "none";
                  }}
                />
              )}
              <div className="min-w-0">
                <h1 className="status-page-title break-words text-xl font-semibold tracking-tight">{statusPage.title}</h1>
                {statusPage.description && (
                  <p className="status-page-description text-sm text-muted-foreground">
                    {statusPage.description}
                  </p>
                )}
              </div>
            </div>
            <ThemeToggle />
          </header>

          {/* Overall Status */}
          <div className="status-page-overall flex flex-col items-center gap-4 pt-14 pb-12 text-center">
            <StatusIcon status={overallStatus.status} />
            <span
              className="text-4xl font-semibold tracking-tight text-balance"
              data-testid="status-page-overall-status"
            >
              {overallStatus.text}
            </span>
            {/* When the page was last read, and when it reads itself again */}
            <div className="flex flex-wrap items-center justify-center gap-x-4 gap-y-1 text-sm text-muted-foreground tabular-nums">
              <span>
                {t("status.messages.last_updated")}: {formatLastUpdated(lastUpdated)}
              </span>
              <span>
                {t("status.messages.refresh_in")}: {formatCountdown(countdown)}
              </span>
              <button
                type="button"
                onClick={() => {
                  refetchStatusPage();
                  refetchMonitors();
                  setLastUpdated(new Date());
                  setCountdown(refreshInterval);
                }}
                className="flex cursor-pointer items-center gap-1.5 text-foreground transition-colors hover:text-link"
              >
                <RefreshCw className="size-3.5" aria-hidden />
                {t("status.messages.refresh_now")}
              </button>
            </div>
          </div>

          {incidents.length > 0 && (
            <div className="mb-6 space-y-4">
              {incidents.map((incident) => (
                <StatusPageIncidentNotice key={incident.id} incident={incident} />
              ))}
            </div>
          )}

          {/* Monitors */}
          <div className="space-y-4">
            {monitorsLoading && (
              <div className="space-y-4">
                {Array.from({ length: 3 }, (_, i) => (
                  <Skeleton key={i} className="h-20 w-full" />
                ))}
              </div>
            )}

            {!monitorsLoading && monitors.length === 0 && (
              <Card>
                <CardContent className="p-6 text-center">
                  <p className="text-muted-foreground">
                    {t("status.messages.no_monitors_configured")}
                  </p>
                </CardContent>
              </Card>
            )}

            {!monitorsLoading && monitors.length > 0 && (
              <>
                {outside.length > 0 && (
                  <div className={PANEL}>
                    {outside.map((monitor) => (
                      <StatusPageMonitorCard key={monitor.id} monitor={monitor} />
                    ))}
                  </div>
                )}
                {sections.map((section) => (
                  <section key={section.id} className="status-page-section space-y-3" data-testid="status-page-section">
                    <h2 className="break-words pt-4 text-left text-base font-semibold">{section.name}</h2>
                    {section.monitors.length > 0 && (
                      <div className={PANEL}>
                        {section.monitors.map((monitor) => (
                          <StatusPageMonitorCard key={monitor.id} monitor={monitor} />
                        ))}
                      </div>
                    )}
                  </section>
                ))}
              </>
            )}
          </div>

          {statusPage.footer_text && (
            <div className="status-page-footer mt-8 pt-8 border-t text-center">
              <p className="text-sm text-muted-foreground">
                {statusPage.footer_text}
              </p>
            </div>
          )}
        </div>

        <div className="text-center">
          <p className="text-xs text-muted-foreground">
            {t("status.messages.powered_by")}{" "}
            <a
              href="https://github.com/0xfurai/peekaping"
              className="underline hover:text-foreground"
            >
              Peekaping
            </a>
          </p>
        </div>
      </div>
    </div>
  );
};

export default PublicStatusPage;
