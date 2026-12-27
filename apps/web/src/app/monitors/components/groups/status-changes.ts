import type { HeartbeatModel } from "@/api";

type Beat = Pick<HeartbeatModel, "monitor_id" | "probe_id" | "status" | "important">;

// Tells which heartbeats can change a monitor's status: the important ones (a change to Up or
// Down), and those whose status isn't the last one seen from the same probe, since a change to
// Pending or Maintenance isn't important. The first one seen counts, as what came before is unknown.
export const createStatusChanges = () => {
  const last = new Map<string, number>();
  return ({ monitor_id, probe_id, status, important }: Beat): boolean => {
    const key = `${monitor_id}:${probe_id}`;
    const changed = last.get(key) !== status;
    last.set(key, status);
    return changed || important;
  };
};
