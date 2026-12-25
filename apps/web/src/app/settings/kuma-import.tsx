import { useId, useRef, useState, type ChangeEvent, type ReactNode } from "react";
import { useMutation, useQueryClient } from "@tanstack/react-query";
import { Loader2 } from "lucide-react";
import { postWorkspaceImportKumaMutation } from "@/api/@tanstack/react-query.gen";
import type { KumaimporthttpReport, WorkspaceportPlannedMonitor, WorkspaceportPlannedRecords } from "@/api/types.gen";
import { Alert, AlertDescription } from "@/components/ui/alert";
import { Button } from "@/components/ui/button";
import { Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle } from "@/components/ui/dialog";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { useLocalizedTranslation } from "@/hooks/useTranslation";
import { dismissWhileIdle } from "@/lib/admin-users";
import {
  isDatabase,
  kumaErrorMessage,
  noteLines,
  outcomeUnknown,
  replacesSettings,
  settingsChanged,
  type NoteLine,
} from "@/lib/kuma-import";
import { affectedByImport, createdLines, importProblems, latestOnly, problemLine, type CreatedLine } from "@/lib/workspace-import";

const GUIDE_URL = "https://docs.peekaping.com/switch-from-uptime-kuma";

type Failure = { message: string; problems: string[] };

// The import from Uptime Kuma (PP-39): the owner chooses a kuma.db file, the server answers what
// importing it would do, and only the button in that preview imports. The server keeps no file
// between the two, so the import sends it again.
export function KumaImport() {
  const { t } = useLocalizedTranslation();
  const queryClient = useQueryClient();
  const inputId = useId();
  const [file, setFile] = useState<File | null>(null);
  const [failure, setFailure] = useState<Failure | null>(null);
  const [report, setReport] = useState<KumaimporthttpReport | null>(null);
  // Apart from the file and the report, which the dialog still shows while it fades out
  const [open, setOpen] = useState(false);
  const upload = useRef<AbortController | null>(null);
  // A file chosen while an earlier one is still being looked at takes its place
  const [checkLatest] = useState(() => latestOnly(isDatabase));

  const refresh = () => queryClient.invalidateQueries({ predicate: (query) => affectedByImport(query.queryKey) });

  const send = useMutation({
    ...postWorkspaceImportKumaMutation(),
    onSuccess: async (answer) => {
      setReport(answer);
      if (answer.preview) return;
      await refresh();
    },
    onError: (error, { signal, body, query }) => {
      if (signal?.aborted) return;
      console.error(error);
      if (!query?.preview && outcomeUnknown(error)) {
        void refresh();
        setFailure({ message: t("settings.workspace_import.kuma.unknown"), problems: [] });
        return;
      }
      if (settingsChanged(error)) {
        // The owner agreed to something else, so they see a new preview, under the reason
        setReport(null);
        start(body as File, true);
      }
      const problems = (importProblems(error) ?? []).map(problemLine);
      setFailure({ message: kumaErrorMessage(error, t), problems });
      // With a preview to go back to, the dialog stays and shows the error, to try again
      if (!report) setOpen(false);
    },
  });

  const close = () => {
    upload.current?.abort();
    setFailure(null);
    setOpen(false);
  };

  const start = (chosen: File, preview: boolean) => {
    upload.current = new AbortController();
    setFailure(null);
    const query = preview ? { preview } : { preview, replaces: report?.replaces };
    send.mutate({ body: chosen, query, signal: upload.current.signal });
  };

  const choose = async (event: ChangeEvent<HTMLInputElement>) => {
    const chosen = event.target.files?.[0];
    // Empty, so that choosing the same file again fires a change
    event.target.value = "";
    if (!chosen) return;
    setFailure(null);
    const valid = await checkLatest(chosen);
    if (valid === undefined) return;
    if (!valid) return setFailure({ message: t("settings.workspace_import.kuma.not_kuma"), problems: [] });
    setFile(chosen);
    setReport(null);
    setOpen(true);
    start(chosen, true);
  };

  const importing = send.isPending && send.variables?.query?.preview === false;
  // An import can't be taken back, so its dialog stays until the answer. A preview can be closed.
  const { onOpenChange, onEscapeKeyDown, onPointerDownOutside } = dismissWhileIdle(importing, close);

  return (
    <section className="flex flex-col gap-3" aria-labelledby={`${inputId}-title`}>
      <div className="flex flex-col gap-1">
        <h3 id={`${inputId}-title`} className="text-sm font-medium">
          {t("settings.workspace_import.kuma.title")}
        </h3>
        <p className="text-sm text-muted-foreground">
          {t("settings.workspace_import.kuma.description")}{" "}
          <a href={GUIDE_URL} target="_blank" rel="noopener noreferrer" className="underline text-blue-600">
            {t("settings.workspace_import.kuma.guide")}
          </a>
        </p>
      </div>
      <div className="flex flex-col gap-2">
        <Label htmlFor={inputId}>{t("settings.workspace_import.kuma.file_label")}</Label>
        <Input id={inputId} type="file" accept=".db,.sqlite,.sqlite3" disabled={send.isPending} onChange={choose} />
      </div>
      {!open && <FailureAlert failure={failure} />}
      <Dialog open={open} onOpenChange={onOpenChange}>
        <DialogContent
          className="max-h-[85vh] overflow-y-auto sm:max-w-2xl"
          showCloseButton={!importing}
          onEscapeKeyDown={onEscapeKeyDown}
          onPointerDownOutside={onPointerDownOutside}
        >
          <KumaReport
            fileName={file?.name ?? ""}
            report={report}
            importing={importing}
            onClose={close}
            failure={failure}
            onConfirm={() => file && start(file, false)}
          />
        </DialogContent>
      </Dialog>
    </section>
  );
}

// What the dialog shows: a wait for the preview, the preview with its two buttons, or what the
// import did
export function KumaReport({
  fileName,
  report,
  importing,
  failure = null,
  onClose,
  onConfirm,
}: {
  fileName: string;
  report: KumaimporthttpReport | null;
  importing: boolean;
  /** Why the import of this preview failed */
  failure?: Failure | null;
  onClose: () => void;
  onConfirm: () => void;
}) {
  const { t } = useLocalizedTranslation();
  if (!report) {
    return (
      <DialogHeader>
        <DialogTitle className="flex items-center gap-2 break-all">
          <Loader2 className="h-4 w-4 shrink-0 animate-spin" />
          {t("settings.workspace_import.kuma.reading", { file: fileName })}
        </DialogTitle>
        <DialogDescription className="sr-only">{t("settings.workspace_import.kuma.title")}</DialogDescription>
      </DialogHeader>
    );
  }
  const created = createdLines(report.created, t);
  const notes = noteLines(report.changes ?? [], t);
  const publicIncidents = (report.records?.incidents ?? []).filter((incident) => incident.public).length;
  const settingsOnly = report.preview && created.length === 0 && replacesSettings(report.changes ?? []);
  const nothing = created.length === 0 && !settingsOnly;
  return (
    <>
      <DialogHeader>
        <DialogTitle className="break-all">
          {report.preview
            ? t("settings.workspace_import.kuma.preview_title", { file: fileName })
            : t("settings.workspace_import.result_title")}
        </DialogTitle>
        <DialogDescription className={report.preview && !nothing ? undefined : "sr-only"}>
          {report.preview && !nothing
            ? t("settings.workspace_import.kuma.preview_description")
            : t("settings.workspace_import.kuma.title")}
        </DialogDescription>
      </DialogHeader>
      {!settingsOnly && (
        <Section
          title={report.preview ? t("settings.workspace_import.kuma.comes_over") : t("settings.workspace_import.created_title")}
        >
          {nothing ? (
            <p className="text-sm text-muted-foreground">
              {report.preview ? t("settings.workspace_import.kuma.nothing") : t("settings.workspace_import.nothing_created")}
            </p>
          ) : (
            <ul className="flex flex-col gap-1 text-sm" data-testid="kuma-created">
              {created.map((line) => (
                <li key={line.key}>
                  <CreatedRecords line={line} records={report.records} />
                </li>
              ))}
            </ul>
          )}
          {publicIncidents > 0 && (
            <p className="text-sm">{t("settings.workspace_import.kuma.open_incidents", { number: publicIncidents })}</p>
          )}
        </Section>
      )}
      {notes.leftOut.length > 0 && (
        <Section title={t("settings.workspace_import.kuma.left_out")}>
          <Notes lines={notes.leftOut} testId="kuma-left-out" />
        </Section>
      )}
      {notes.changed.length > 0 && (
        <Section title={t("settings.workspace_import.kuma.changed")}>
          <Notes lines={notes.changed} testId="kuma-changed" />
        </Section>
      )}
      {!nothing && notes.leftOut.length + notes.changed.length === 0 && (
        <p className="text-sm text-muted-foreground">{t("settings.workspace_import.kuma.all")}</p>
      )}
      <FailureAlert failure={failure} />
      <div className="flex justify-end gap-2">
        <Button type="button" variant={report.preview && !nothing ? "outline" : "default"} disabled={importing} onClick={onClose}>
          {report.preview && !nothing ? t("common.cancel") : t("settings.workspace_import.close")}
        </Button>
        {report.preview && !nothing && (
          <Button type="button" disabled={importing} onClick={onConfirm}>
            {importing && <Loader2 className="mr-2 h-4 w-4 animate-spin" />}
            {importing ? t("settings.workspace_import.importing") : t("settings.workspace_import.confirm_button")}
          </Button>
        )}
      </div>
    </>
  );
}

function FailureAlert({ failure }: { failure: Failure | null }) {
  if (!failure) return null;
  return (
    <Alert variant="destructive">
      <AlertDescription>
        {failure.message}
        {failure.problems.length > 0 && (
          <ul className="list-disc pl-5 break-words">
            {failure.problems.map((problem, index) => (
              <li key={index}>{problem}</li>
            ))}
          </ul>
        )}
      </AlertDescription>
    </Alert>
  );
}

function Section({ title, children }: { title: string; children: ReactNode }) {
  return (
    <section className="flex flex-col gap-1" aria-label={title}>
      <h3 className="text-sm font-medium">{title}</h3>
      {children}
    </section>
  );
}

// A count that opens to the names behind it. An import answers no names, only counts.
function CreatedRecords({ line, records }: { line: CreatedLine; records?: WorkspaceportPlannedRecords }) {
  const { t } = useLocalizedTranslation();
  const count = `${line.label}: ${line.count}`;
  if (!records) return <>{count}</>;
  return (
    <details>
      <summary className="cursor-pointer">{count}</summary>
      <ul className="list-disc pl-8 text-muted-foreground break-words">
        {recordNames(records, line.key, t("settings.workspace_import.kuma.paused")).map((name, index) => (
          <li key={index}>{name}</li>
        ))}
      </ul>
    </details>
  );
}

const monitorName = (monitor: WorkspaceportPlannedMonitor, groups: Map<string, string>, paused: string) => {
  const group = monitor.groupRef && groups.get(monitor.groupRef);
  const about = [monitor.type, ...(monitor.active ? [] : [paused])].join(", ");
  return `${group ? `${group} / ` : ""}${monitor.name} (${about})`;
};

function recordNames(records: WorkspaceportPlannedRecords, key: CreatedLine["key"], paused: string): string[] {
  switch (key) {
    case "monitors": {
      const groups = new Map((records.monitorGroups ?? []).map((group) => [group.ref, group.name]));
      return (records.monitors ?? []).map((monitor) => monitorName(monitor, groups, paused));
    }
    case "monitorGroups":
      return (records.monitorGroups ?? []).map((group) => group.name);
    case "notificationChannels":
      return (records.notificationChannels ?? []).map((channel) => `${channel.name} (${channel.type})`);
    case "statusPages":
      return (records.statusPages ?? []).map((page) => `${page.title} (${page.slug})`);
    case "incidents":
      return (records.incidents ?? []).map((incident) => `${incident.title} (${incident.page})`);
    default:
      return records[key] ?? [];
  }
}

function Notes({ lines, testId }: { lines: NoteLine[]; testId: string }) {
  const { t } = useLocalizedTranslation();
  return (
    <ul className="list-disc pl-5 text-sm flex flex-col gap-1 break-words" data-testid={testId}>
      {lines.map((line) => (
        <li key={line.key}>
          {line.text}
          {line.records.length > 0 && <p className="text-muted-foreground">{line.records.join(", ")}</p>}
          {line.monitors.length > 0 && (
            <p className="text-muted-foreground">
              {t("settings.workspace_import.kuma.loses_channel", { monitors: line.monitors.join(", ") })}
            </p>
          )}
        </li>
      ))}
    </ul>
  );
}
