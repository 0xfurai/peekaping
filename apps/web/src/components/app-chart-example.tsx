"use client";

import * as React from "react";
import {
  CartesianGrid,
  Area,
  ComposedChart,
  Line,
  ReferenceArea,
  ReferenceLine,
  XAxis,
  YAxis,
} from "recharts";

import {
  Card,
  CardContent,
  CardFooter,
  CardHeader,
  CardTitle,
} from "@/components/ui/card";
import {
  type ChartConfig,
  ChartContainer,
  ChartTooltip,
  ChartTooltipContent,
} from "@/components/ui/chart";
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@/components/ui/select";
import { useQuery } from "@tanstack/react-query";
import { getMonitorsByIdStatsPointsOptions } from "@/api/@tanstack/react-query.gen";
import type { MonitorModelLocation, MonitorStatPoint } from "@/api";
import { useTimezone } from "../context/timezone-context";
import { formatDateToTimezone } from "../lib/formatDateToTimezone";
import { useLocalizedTranslation } from "@/hooks/useTranslation";
import { NoData } from "@/components/no-data";
import { cn } from "@/lib/utils";
// import { useMemo } from "react";

function getStatusRanges(data: MonitorStatPoint[]) {
  if (!data.length) return [];
  const ranges = [];
  let startIdx = 0;
  let currentColor = getColor(data[0]);

  function getColor(point: MonitorStatPoint) {
    if (!point) return null;
    if (point.maintenance) return "rgba(0, 0, 255, 0.5)";
    if (point.up !== 0 && point.down !== 0) return "rgba(255, 215, 0, 0.15)";
    if (point.up === 0 && point.down !== 0) return "rgba(255, 0, 0, 0.15)";
    if (point.up !== 0 && point.down === 0) return "none";
    return null;
  }

  for (let i = 1; i < data.length; i++) {
    const color = getColor(data[i]);
    if (color !== currentColor) {
      if (currentColor && data[startIdx].timestamp !== data[i].timestamp) {
        let x1 = data[startIdx].timestamp;
        // If currentColor is red and previous color is not yellow, shift left
        if (
          currentColor === "rgba(255, 0, 0, 0.15)" &&
          getColor(data[startIdx - 1]) !== "rgba(255, 215, 0, 0.15)" &&
          startIdx > 0
        ) {
          x1 = data[startIdx - 1].timestamp;
        }
        ranges.push({
          x1,
          x2: data[i].timestamp,
          color: currentColor,
        });
      }
      startIdx = i;
      currentColor = color;
    }
  }
  // Push the last range, filter zero-width
  if (
    currentColor &&
    data[startIdx].timestamp !== data[data.length - 1].timestamp
  ) {
    let x1 = data[startIdx].timestamp;
    if (
      currentColor === "rgba(255, 0, 0, 0.15)" &&
      getColor(data[startIdx - 1]) !== "rgba(255, 215, 0, 0.15)" &&
      startIdx > 0
    ) {
      x1 = data[startIdx - 1].timestamp;
    }
    ranges.push({
      x1,
      x2: data[data.length - 1].timestamp,
      color: currentColor,
    });
  }
  return ranges;
}

const chartConfig = {
  // visitors: {
  //   label: "Visitors",
  // },
} satisfies ChartConfig;

type TimeRange = "30m" | "3h" | "6h" | "24h" | "1week";

// The labels are literal t() calls because i18n:parse deletes any key it can't find in one
const timeRanges: { range: TimeRange; short: string; label: (t: (key: string) => string) => string }[] = [
  { range: "30m", short: "30m", label: (t) => t("timezone.last_30_minutes") },
  { range: "3h", short: "3h", label: (t) => t("timezone.last_3_hours") },
  { range: "6h", short: "6h", label: (t) => t("timezone.last_6_hours") },
  { range: "24h", short: "24h", label: (t) => t("timezone.last_24_hours") },
  { range: "1week", short: "7d", label: (t) => t("timezone.last_7_days") },
];

// The location select's value for the monitor as a whole. A probe's id can't be this: ids are
// generated, and the local probe's is "local".
const ALL_LOCATIONS = "all-locations";

// `locations` are the monitor's, given when it runs on more than one probe: the chart can then be
// filtered to one of them.
export function Chart({
  id,
  locations,
  slowResponseThresholdMs,
}: {
  id: string;
  locations?: MonitorModelLocation[];
  slowResponseThresholdMs?: number | null;
}) {
  const [timeRange, setTimeRange] = React.useState<TimeRange>("30m");
  const [location, setLocation] = React.useState(ALL_LOCATIONS);
  // A location the monitor no longer has, such as after its probes changed, is all of them
  const probeId = locations?.some((l) => l.probe_id === location)
    ? location
    : undefined;
  const gradientId = React.useId();
  const { timezone } = useTimezone();
  const { t } = useLocalizedTranslation();

  // Helper to map timeRange to custom uptime params
  function getCustomUptimeParams(range: TimeRange) {
    const now = new Date();
    // const now = new Date("2025-06-04T20:00:00Z");
    // Truncate seconds and ms to the closest earlier minute
    now.setSeconds(0, 0);
    const since = new Date(now);
    let granularity = "minute";
    switch (range) {
      case "30m":
        since.setMinutes(now.getMinutes() - 30);
        granularity = "minute";
        break;
      case "3h":
        since.setHours(now.getHours() - 3);
        granularity = "minute";
        break;
      case "6h":
        since.setHours(now.getHours() - 6);
        granularity = "minute";
        break;
      case "24h":
        since.setDate(now.getDate() - 1);
        granularity = "hour";
        break;
      case "1week":
        since.setDate(now.getDate() - 7);
        granularity = "hour";
        break;
      default:
        break;
    }
    // Truncate seconds and ms for 'since' as well
    since.setSeconds(0, 0);
    return {
      since: since.toISOString(),
      until: now.toISOString(),
      granularity,
    };
  }

  // Only use custom uptime endpoint
  const { data: statpointsDataRaw } = useQuery({
    ...getMonitorsByIdStatsPointsOptions({
      path: { id: id! },
      query: { ...getCustomUptimeParams(timeRange), probe_id: probeId },
    }),
    refetchInterval: 20 * 1000,
    enabled: !!id,
  });

  // Map MonitorStatPoint to chart fields
  const chartData: unknown[] =
    statpointsDataRaw?.data?.points?.map((el) => {
      if (el.maintenance) {
        return {
          timestamp: el.timestamp,
          up: 0,
          down: 0,
          ping_max: null,
          ping: null,
          ping_min: null,
          maintenance: el.maintenance,
        };
      }

      return {
        timestamp: el.timestamp,
        up: el.up,
        down: el.down,
        ping_max: el.up ? el.ping_max : null,
        ping: el.up ? el.ping : null,
        ping_min: el.up ? el.ping_min : null,
        maintenance: el.maintenance,
      };
    }) || [];

  const statusRanges = getStatusRanges(chartData as MonitorStatPoint[]);

  // undefined while the first response is pending, so the footer stays blank instead of reading
  // "No data"; null once the API says there is nothing to measure
  const loaded = statpointsDataRaw?.data !== undefined;
  const stat = (value: number | null | undefined) =>
    loaded ? (value ?? null) : undefined;

  const statsArray = [
    {
      key: "min",
      label: t("timezone.minimum"),
      value: stat(statpointsDataRaw?.data?.minPing),
    },
    {
      key: "max",
      label: t("timezone.maximum"),
      value: stat(statpointsDataRaw?.data?.maxPing),
    },
    {
      key: "avg",
      label: t("timezone.average"),
      value: stat(statpointsDataRaw?.data?.avgPing),
    },
    {
      key: "uptime",
      label: t("timezone.uptime"),
      value: stat(statpointsDataRaw?.data?.uptime),
    },
  ];

  return (
    <Card className="gap-2 pt-4 pb-0">
      <CardHeader className="flex flex-wrap items-center gap-2 px-5">
        <div className="grid flex-1 gap-1 text-left">
          <CardTitle>{t("timezone.response_time")}</CardTitle>
        </div>
        <div className="flex gap-2 items-center">
          {locations && locations.length > 1 && (
            <Select value={probeId ?? ALL_LOCATIONS} onValueChange={setLocation}>
              <SelectTrigger
                className="w-[180px] rounded-lg sm:ml-auto"
                aria-label={t("monitors.view.locations.select_label")}
                data-testid="chart-location-select"
              >
                <SelectValue />
              </SelectTrigger>
              <SelectContent className="rounded-xl">
                <SelectItem value={ALL_LOCATIONS} className="rounded-lg">
                  {t("monitors.view.locations.all")}
                </SelectItem>
                {locations.map((l) => (
                  <SelectItem
                    key={l.probe_id}
                    value={l.probe_id}
                    className="rounded-lg"
                  >
                    {l.probe_name || l.probe_id}
                  </SelectItem>
                ))}
              </SelectContent>
            </Select>
          )}
          <div role="group" aria-label={t("timezone.response_time")} className="flex rounded-lg bg-muted p-0.5">
            {timeRanges.map(({ range, short, label }) => (
              <button
                key={range}
                type="button"
                aria-pressed={timeRange === range}
                aria-label={label(t)}
                title={label(t)}
                onClick={() => setTimeRange(range)}
                className={cn(
                  "cursor-pointer rounded-md px-2.5 py-1 text-xs font-medium text-muted-foreground outline-none hover:text-foreground focus-visible:ring-2 focus-visible:ring-ring",
                  timeRange === range && "bg-card text-foreground shadow-xs"
                )}
              >
                {short}
              </button>
            ))}
          </div>
        </div>
      </CardHeader>

      <CardContent className="px-2 sm:px-5">
        <ChartContainer
          config={chartConfig}
          className="aspect-auto h-[250px] w-full"
        >
          <ComposedChart
            data={chartData}
            accessibilityLayer
            margin={{ left: 12, right: 12 }}
          >
            <defs>
              <linearGradient id={gradientId} x1="0" y1="0" x2="0" y2="1">
                <stop offset="0%" stopColor="var(--primary)" stopOpacity={0.35} />
                <stop offset="100%" stopColor="var(--primary)" stopOpacity={0.02} />
              </linearGradient>
            </defs>
            <CartesianGrid vertical={false} />
            <XAxis
              dataKey="timestamp"
              tickLine={false}
              axisLine={false}
              tickMargin={8}
              minTickGap={48}
              tickFormatter={(timestamp) => {
                return formatDateToTimezone(timestamp, timezone, {
                  year: undefined,
                  month: timeRange === "1week" ? "short" : undefined,
                  day: timeRange === "1week" ? "numeric" : undefined,
                  hour: "2-digit",
                  minute: "2-digit",
                  second: undefined,
                });
              }}
            />
            <YAxis
              tickLine={false}
              axisLine={false}
              width={64}
              tickFormatter={(value) => `${value}\u00a0${t("timezone.ms")}`}
            />
            <ChartTooltip
              cursor={false}
              content={
                <ChartTooltipContent
                  labelFormatter={(_, points) => {
                    return formatDateToTimezone(
                      points[0].payload.timestamp,
                      timezone,
                      {
                        month: "short",
                        day: "numeric",
                        hour: "2-digit",
                        minute: "2-digit",
                      }
                    );
                  }}
                  indicator="dot"
                />
              }
            />
            {/* The average is what the chart is about; the fastest and slowest check frame it */}
            {["ping_max", "ping_min"].map((key) => (
              <Line
                key={key}
                dataKey={key}
                type="monotone"
                stroke="var(--primary)"
                strokeOpacity={0.35}
                strokeWidth={1}
                dot={false}
                connectNulls={false}
                isAnimationActive={false}
              />
            ))}
            <Area
              dataKey="ping"
              type="monotone"
              stroke="var(--primary)"
              strokeWidth={2}
              fill={`url(#${gradientId})`}
              dot={false}
              connectNulls={false}
              isAnimationActive={false}
            />
            {slowResponseThresholdMs != null && slowResponseThresholdMs > 0 && (
              <ReferenceLine
                y={slowResponseThresholdMs}
                ifOverflow="extendDomain"
                stroke="var(--status-pending)"
                strokeDasharray="4 4"
                strokeWidth={1.5}
                label={{
                  value: t("monitors.view.slow_response_threshold_line", {
                    ms: slowResponseThresholdMs,
                  }),
                  position: "insideTopRight",
                  fill: "var(--status-pending)",
                  fontSize: 12,
                }}
              />
            )}
            {statusRanges
              .filter((e: { color: string | null }) => e.color !== "none")
              .map(
                (
                  {
                    x1,
                    x2,
                    color,
                  }: {
                    x1: number | undefined;
                    x2: number | undefined;
                    color: string;
                  },
                  idx: number
                ) => (
                  <ReferenceArea
                    key={idx}
                    x1={x1 ?? 0}
                    x2={x2 ?? 0}
                    strokeOpacity={0}
                    fill={color}
                  />
                )
              )}
          </ComposedChart>
        </ChartContainer>
      </CardContent>

      <CardFooter className="flex flex-col items-stretch space-y-0 border-t p-0 [.border-t]:pt-0">
        <div className="grid grid-cols-2 md:grid-cols-4">
          {statsArray.map(
            (item: {
              key: string;
              label: string;
              value: number | null | undefined;
            }) => (
              <div
                key={item.key}
                className="flex flex-col gap-1.5 border-l px-5 py-4 first:border-l-0 max-md:odd:border-l-0"
              >
                <span className="text-xs text-muted-foreground">
                  {item.label}
                </span>
                <span className="text-lg font-semibold leading-none tabular-nums">
                  {item.value === undefined ? (
                    <>&nbsp;</>
                  ) : item.value === null ? (
                    <NoData />
                  ) : (
                    <>
                      {item.value.toLocaleString()}{" "}
                      <span className="text-sm font-normal text-muted-foreground">
                        {item.key === "uptime" ? "%" : "ms"}
                      </span>
                    </>
                  )}
                </span>
              </div>
            )
          )}
        </div>
      </CardFooter>
    </Card>
  );
}
