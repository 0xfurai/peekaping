import { isAxiosError } from "axios";
import type { WorkspaceportChange } from "@/api/types.gen";
import { changeMessage } from "./workspace-import";
import { workspaceErrorMessage } from "./workspace-errors";

// What the import from Uptime Kuma shows (PP-39): whether the chosen file can be a database, why the
// server refused one, and what doesn't come over or comes over changed.

type Translate = (key: string, vars?: Record<string, unknown>) => string;

const PREFIX = "settings.workspace_import.kuma";

const SQLITE_HEADER = "SQLite format 3\0";

/** Whether the file starts like an SQLite database, so that another file isn't uploaded in vain. */
export const isDatabase = async (file: Blob): Promise<boolean> => {
  const start = await file.slice(0, SQLITE_HEADER.length).text().catch(() => "");
  return start === SQLITE_HEADER;
};

const REFUSALS: Record<string, string> = {
  NOT_KUMA_DATABASE: "not_kuma",
  KUMA_DATABASE_DAMAGED: "damaged",
  KUMA_VERSION_NOT_SUPPORTED: "old_version",
  KUMA_SETUP_TOO_LARGE: "setup_too_large",
  413: "too_large",
  429: "busy",
};

/** Why an upload failed, in the user's language when it is a reason we know. */
export const kumaErrorMessage = (error: unknown, t: Translate): string => {
  const response = isAxiosError(error) ? error.response : undefined;
  const code = (response?.data as { error?: { code?: string } } | undefined)?.error?.code;
  const refusal = REFUSALS[code ?? ""] ?? REFUSALS[response?.status ?? ""];
  return refusal ? t(`${PREFIX}.${refusal}`) : workspaceErrorMessage(error, t, t("settings.workspace_import.failed"));
};

// The sentence of a note, by its kind, or by its kind and reason where the reason has one of its own
const NOTES: Record<string, string> = {
  kuma_monitor_skipped_type: "notes.monitor_type",
  kuma_monitor_skipped_upside_down: "notes.upside_down",
  kuma_skipped_invalid: "notes.invalid",
  kuma_channel_skipped_provider: "notes.provider",
  "kuma_channel_skipped_provider:apprise": "notes.apprise",
  kuma_maintenance_skipped: "notes.maintenance",
  kuma_setting_dropped: "notes.setting",
  "kuma_setting_dropped:domain_expiry_notification": "notes.domain_expiry",
  kuma_value_changed: "notes.value",
  "kuma_value_changed:payload": "notes.webhook_payload",
  "kuma_value_changed:monitor_group": "notes.page_group",
  kuma_name_changed: "notes.name",
  kuma_paused_by_group: "notes.paused_by_group",
  kuma_push_url: "notes.push_url",
  retention_replaced: "notes.retention",
  cert_days_replaced: "notes.cert_days",
  "kuma_not_imported:user": "notes.users",
  "kuma_not_imported:api_key": "notes.api_keys",
  "kuma_not_imported:incident": "notes.incidents",
  "kuma_not_imported:remote_browser": "notes.remote_browsers",
};

// The kinds about a record that stays behind. The workspace import's own say so in their name.
const leftOut = (kind: string) => kind === "kuma_not_imported" || (kind !== "kuma_name_changed" && kind.includes("_skipped"));

// The kinds whose reason is the name of a field or a setting in Uptime Kuma's database
const NAMES_A_SETTING = new Set(["kuma_setting_dropped", "kuma_value_changed"]);

/** A column or key of Uptime Kuma as words: "packet_size" and "keepDataPeriodDays" */
export const settingName = (setting: string): string =>
  setting
    .replace(/([a-z0-9])([A-Z])/g, "$1 $2")
    .replace(/[_.]+/g, " ")
    .toLowerCase();

// The kinds and reasons whose sentence holds the values itself
const IN_ITS_SENTENCE = new Set(["domain_expiry_notification", "retention_replaced", "cert_days_replaced"]);

export type NoteLine = {
  key: string;
  text: string;
  /** The records it is about, each with the values that changed */
  records: string[];
  /** The monitors that lose a skipped channel */
  monitors: string[];
};

const detail = ({ from, to }: WorkspaceportChange) => (from && to ? `${from} → ${to}` : from || to || "");

const recordText = (change: WorkspaceportChange): string => {
  const values = change.kind.startsWith("kuma_") ? detail(change) : "";
  if (change.name && values) return `${change.name} (${values})`;
  return change.name || values;
};

const noteText = (change: WorkspaceportChange, t: Translate): string | undefined => {
  const key = NOTES[`${change.kind}:${change.reason ?? ""}`] ?? NOTES[change.kind];
  if (!key) return undefined;
  const reason = NAMES_A_SETTING.has(change.kind) ? settingName(change.reason ?? "") : change.reason;
  return t(`${PREFIX}.${key}`, { reason, number: change.from, from: change.from, to: change.to });
};

/**
 * The changes of an import as two lists of sentences, each with the records it is about: the same
 * thing about forty monitors is one line and not forty.
 */
export const noteLines = (changes: WorkspaceportChange[], t: Translate): { leftOut: NoteLine[]; changed: NoteLine[] } => {
  const lines = { leftOut: new Map<string, NoteLine>(), changed: new Map<string, NoteLine>() };
  for (const change of changes) {
    const list = leftOut(change.kind) ? lines.leftOut : lines.changed;
    const note = noteText(change, t);
    // A change of the workspace import names its record in its own sentence
    const text = note ?? changeMessage(change, t);
    // Each skipped channel keeps the monitors that lose it to itself
    const key = `${change.kind}:${text}:${change.monitors ? change.ref : ""}`;
    const line = list.get(key) ?? { key, text, records: [], monitors: [] };
    const record = note && change.record !== "file" && !IN_ITS_SENTENCE.has(change.reason ?? change.kind) ? recordText(change) : "";
    if (record) line.records.push(record);
    line.monitors = [...new Set([...line.monitors, ...(change.monitors ?? [])])];
    list.set(key, line);
  }
  return { leftOut: [...lines.leftOut.values()], changed: [...lines.changed.values()] };
};
