import { useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Pencil, Plus, Trash } from "lucide-react";
import {
  deleteStatusPagesIncidentsByIdByIncidentIdMutation,
  getStatusPagesIncidentsByIdOptions,
  getStatusPagesIncidentsByIdQueryKey,
  patchStatusPagesIncidentsByIdByIncidentIdMutation,
} from "@/api/@tanstack/react-query.gen";
import type { StatusPageIncident } from "@/api/types.gen";
import { LoadError } from "@/components/load-error";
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
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import { SectionCard } from "@/components/section-card";
import { useTimezone } from "@/context/timezone-context";
import { useLocalizedTranslation } from "@/hooks/useTranslation";
import { formatDateToTimezone } from "@/lib/formatDateToTimezone";
import { cn, commonMutationErrorHandler } from "@/lib/utils";
import IncidentDialog from "./incident-dialog";

// The incidents of a saved status page. Each change is saved at once, apart from the page's form.
const IncidentsCard = ({ statusPageId }: { statusPageId: string }) => {
  const { t } = useLocalizedTranslation();
  const { timezone } = useTimezone();
  const queryClient = useQueryClient();
  // The incident in the dialog, "new" for one to post
  const [editing, setEditing] = useState<StatusPageIncident | "new">();
  const [deleting, setDeleting] = useState<StatusPageIncident>();

  const path = { id: statusPageId };
  const { data, isLoading, isError, refetch } = useQuery(getStatusPagesIncidentsByIdOptions({ path }));
  const incidents = data?.data ?? [];

  const settled = {
    onSuccess: () => queryClient.invalidateQueries({ queryKey: getStatusPagesIncidentsByIdQueryKey({ path }) }),
    onError: commonMutationErrorHandler(t("status_pages.incidents.save_failed")),
  };
  const update = useMutation({ ...patchStatusPagesIncidentsByIdByIncidentIdMutation(), ...settled });
  const remove = useMutation({ ...deleteStatusPagesIncidentsByIdByIncidentIdMutation(), ...settled });

  const format = (time: string) => formatDateToTimezone(time, timezone);

  return (
    <SectionCard>
      <CardHeader>
        <CardTitle>{t("status_pages.incidents.title")}</CardTitle>
        <CardDescription>{t("status_pages.incidents.info")}</CardDescription>
        <Button type="button" variant="outline" size="sm" className="mt-2 w-fit" onClick={() => setEditing("new")}>
          <Plus className="h-4 w-4" />
          {t("status_pages.incidents.post")}
        </Button>
      </CardHeader>
      <CardContent className="space-y-3">
        {isError && <LoadError onRetry={refetch} />}
        {!isLoading && !isError && incidents.length === 0 && (
          <p className="text-sm">{t("status_pages.incidents.none")}</p>
        )}
        {incidents.map((incident) => (
          <div
            key={incident.id}
            role="group"
            aria-label={incident.title}
            data-testid="incident"
            className={cn(
              "flex items-start justify-between gap-2 rounded-md border p-3",
              incident.resolved_at && "text-muted-foreground"
            )}
          >
            <div className="min-w-0 space-y-1">
              <div className="flex flex-wrap items-center gap-2">
                <span className="break-words font-medium">{incident.title}</span>
                <Badge variant="outline">{t(`status_pages.incidents.severity_${incident.severity}`)}</Badge>
              </div>
              <p className="text-xs text-muted-foreground">
                {incident.resolved_at
                  ? t("status_pages.incidents.resolved", { time: format(incident.resolved_at) })
                  : t("status_pages.incidents.posted", { time: format(incident.created_at) })}
              </p>
            </div>
            <div className="flex shrink-0 items-center">
              <Button
                type="button"
                variant="ghost"
                size="sm"
                disabled={update.isPending}
                onClick={() =>
                  update.mutate({
                    path: { ...path, incidentId: incident.id },
                    body: { resolved: !incident.resolved_at },
                  })
                }
              >
                {incident.resolved_at ? t("status_pages.incidents.reopen") : t("status_pages.incidents.resolve")}
              </Button>
              <Button
                type="button"
                variant="ghost"
                size="icon"
                aria-label={t("status_pages.incidents.edit")}
                onClick={() => setEditing(incident)}
              >
                <Pencil className="h-4 w-4" />
              </Button>
              <Button
                type="button"
                variant="ghost"
                size="icon"
                aria-label={t("status_pages.incidents.delete")}
                onClick={() => setDeleting(incident)}
              >
                <Trash className="h-4 w-4" />
              </Button>
            </div>
          </div>
        ))}
      </CardContent>

      {editing && (
        <IncidentDialog
          statusPageId={statusPageId}
          incident={editing === "new" ? undefined : editing}
          onClose={() => setEditing(undefined)}
        />
      )}

      <AlertDialog open={!!deleting} onOpenChange={(open) => !open && setDeleting(undefined)}>
        <AlertDialogContent>
          <AlertDialogHeader>
            <AlertDialogTitle>{t("status_pages.incidents.delete")}</AlertDialogTitle>
            <AlertDialogDescription>
              {t("status_pages.incidents.delete_description", { title: deleting?.title })}
            </AlertDialogDescription>
          </AlertDialogHeader>
          <AlertDialogFooter>
            <AlertDialogCancel>{t("common.cancel")}</AlertDialogCancel>
            <AlertDialogAction
              className="bg-destructive text-white hover:bg-destructive/90"
              onClick={() => deleting && remove.mutate({ path: { ...path, incidentId: deleting.id } })}
            >
              {t("common.delete")}
            </AlertDialogAction>
          </AlertDialogFooter>
        </AlertDialogContent>
      </AlertDialog>
    </SectionCard>
  );
};

export default IncidentsCard;
