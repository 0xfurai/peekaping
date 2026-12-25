import type { MonitorMonitorResponseDto } from "@/api";
import type { ProbeProbeResponse } from "@/api/types.gen";
import { LOCAL_PROBE_ID } from "@/app/probes/components/local-probe";
import { monitorProbeIds } from "./codec";
import { isServerType } from "./server-types";

// The i18n key of the message the form shows for a probe that doesn't run the monitor's type
export const UNSUPPORTED_PROBE_MESSAGE = "monitors.form.shared.probe.unsupported";

// A probe that lists no types runs every type. A push or manual monitor needs no executor on
// a probe, since the server judges it itself, and the types a probe lists are the ones it can check:
// a probe's instances leave these out, so they run wherever they are put (on the local probe alone).
export const probeRunsType = (probe: Pick<ProbeProbeResponse, "supported_types">, type: string): boolean =>
  isServerType(type) || probe.supported_types.length === 0 || probe.supported_types.includes(type);

// The probes a monitor of the type runs on. A push or manual monitor is fixed to the local probe, whichever
// probes the form holds.
export const probeIdsOf = (type: string, probeIds: string[]): string[] =>
  isServerType(type) ? [LOCAL_PROBE_ID] : probeIds;

// The probes a new monitor of the type starts on: every enabled probe that runs the type, the local
// one included, in the list's order. An offline probe stays in, since it may be back by the time
// the monitor is. Before the probes load, the monitor starts on the local probe alone. A push
// monitor gets the same list, and is submitted on the local probe by withEffectiveProbes.
export const defaultProbeIds = (type: string, probes: ProbeProbeResponse[]): string[] =>
  probes.length === 0
    ? [LOCAL_PROBE_ID]
    : probes.filter((probe) => !probe.disabled && probeRunsType(probe, type)).map((probe) => probe.id);

// The form's values as they are checked and submitted: a push or manual monitor is on the local probe even
// when the form holds none (the field shows Local). The form itself keeps what the user chose, so
// a switch away from push brings the earlier selection back.
export const withEffectiveProbes = <T extends { type: string; probe_ids: string[] }>(values: T): T => ({
  ...values,
  probe_ids: probeIdsOf(values.type, values.probe_ids),
});

// Whether the lists hold the same probes, whatever their order
const sameProbes = (a: string[], b: string[]): boolean =>
  a.length === b.length && [...a].sort().join("\0") === [...b].sort().join("\0");

// The ids of the probes a monitor runs on that don't run its type, in the monitor's order. A monitor
// with no probes is on the local probe, as is a push monitor, and the local probe runs every type.
// A probe the list doesn't hold isn't named: nothing says what it runs.
export const unsupportedProbeIds = (
  monitor: { type: string; probe_ids?: string[] | null },
  probes: ProbeProbeResponse[]
): string[] =>
  probeIdsOf(monitor.type, monitorProbeIds(monitor)).filter((id) => {
    const probe = probes.find((candidate) => candidate.id === id);
    return probe !== undefined && !probeRunsType(probe, monitor.type);
  });

// The message for a monitor on a probe that doesn't run its type, if it is on one. The type's
// schema can't tell, since which probes run which types comes from the probes query. A probe the
// list doesn't hold is left to the server.
export const probeTypeError = (
  values: { type: string; probe_ids: string[] },
  probes: ProbeProbeResponse[],
  saved?: Pick<MonitorMonitorResponseDto, "type" | "probe_ids">
): string | undefined => {
  const probeIds = probeIdsOf(values.type, values.probe_ids);
  // The server doesn't check an update that keeps the saved type and probes, so that a monitor
  // whose probe stopped running its type can still be renamed
  if (saved && saved.type === values.type && sameProbes(probeIds, monitorProbeIds(saved))) {
    return undefined;
  }
  // The probes the form has chosen, as they are: a form with none chosen is refused elsewhere, not
  // checked here as the local probe
  const unsupported = probeIds.some((id) => {
    const probe = probes.find((candidate) => candidate.id === id);
    return probe !== undefined && !probeRunsType(probe, values.type);
  });
  return unsupported ? UNSUPPORTED_PROBE_MESSAGE : undefined;
};
