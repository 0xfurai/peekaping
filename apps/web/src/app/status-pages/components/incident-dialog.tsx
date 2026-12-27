import { zodResolver } from "@hookform/resolvers/zod";
import { useMutation, useQueryClient } from "@tanstack/react-query";
import { useForm } from "react-hook-form";
import { z } from "zod";
import {
  getStatusPagesIncidentsByIdQueryKey,
  patchStatusPagesIncidentsByIdByIncidentIdMutation,
  postStatusPagesIncidentsByIdMutation,
} from "@/api/@tanstack/react-query.gen";
import type { StatusPageIncident } from "@/api/types.gen";
import { Button } from "@/components/ui/button";
import { Dialog, DialogContent, DialogFooter, DialogHeader, DialogTitle } from "@/components/ui/dialog";
import { Form, FormControl, FormField, FormItem, FormLabel, FormMessage } from "@/components/ui/form";
import { Input } from "@/components/ui/input";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select";
import { Textarea } from "@/components/ui/textarea";
import { useReturnFocus } from "@/hooks/useReturnFocus";
import { useLocalizedTranslation } from "@/hooks/useTranslation";
import { commonMutationErrorHandler } from "@/lib/utils";

const SEVERITIES = ["info", "warning", "critical"] as const;

// The lengths are the server's (status_page.incidents.go), which the fields' maxLength keeps to
const incidentSchema = z.object({
  title: z.string().trim().min(1, "status_pages.incidents.title_required"),
  message: z.string(),
  severity: z.enum(SEVERITIES),
});

type IncidentFormValues = z.infer<typeof incidentSchema>;

// Posts an incident on the page, or edits the one it is given
const IncidentDialog = ({
  statusPageId,
  incident,
  onClose,
}: {
  statusPageId: string;
  incident?: StatusPageIncident;
  onClose: () => void;
}) => {
  const { t } = useLocalizedTranslation();
  const queryClient = useQueryClient();
  const returnFocus = useReturnFocus();
  const form = useForm<IncidentFormValues>({
    resolver: zodResolver(incidentSchema),
    defaultValues: {
      title: incident?.title ?? "",
      message: incident?.message ?? "",
      severity: incident?.severity ?? "info",
    },
  });

  const { dirtyFields } = form.formState;

  const path = { id: statusPageId };
  const settled = {
    onSuccess: () => queryClient.invalidateQueries({ queryKey: getStatusPagesIncidentsByIdQueryKey({ path }) }),
    onError: commonMutationErrorHandler(t("status_pages.incidents.save_failed")),
  };
  const create = useMutation({ ...postStatusPagesIncidentsByIdMutation(), ...settled });
  const update = useMutation({ ...patchStatusPagesIncidentsByIdByIncidentIdMutation(), ...settled });
  const isPending = create.isPending || update.isPending;

  // An edit sends only what was changed here, so it keeps what another member changed meanwhile.
  // Given to mutate, onClose isn't called once this dialog is gone, so a save that ends after the
  // member left the dialog doesn't close the next one
  const onSubmit = (body: IncidentFormValues) =>
    incident
      ? update.mutate(
          {
            path: { ...path, incidentId: incident.id },
            body: {
              title: dirtyFields.title ? body.title : undefined,
              message: dirtyFields.message ? body.message : undefined,
              severity: dirtyFields.severity ? body.severity : undefined,
            },
          },
          { onSuccess: onClose }
        )
      : create.mutate({ path, body }, { onSuccess: onClose });

  const action = incident ? t("common.save") : t("status_pages.incidents.post");

  return (
    <Dialog open onOpenChange={(open) => !open && onClose()}>
      <DialogContent
        className="max-h-[90vh] overflow-y-auto"
        onCloseAutoFocus={returnFocus}
        aria-describedby={undefined}
      >
        <DialogHeader>
          <DialogTitle>{incident ? t("status_pages.incidents.edit") : t("status_pages.incidents.post")}</DialogTitle>
        </DialogHeader>
        <Form {...form}>
          <form onSubmit={form.handleSubmit(onSubmit)} className="space-y-4">
            {/* What is typed after the save was sent would go with the dialog */}
            <fieldset disabled={isPending} className="min-w-0 space-y-4">
              <FormField
                control={form.control}
                name="title"
                render={({ field }) => (
                  <FormItem>
                    <FormLabel>{t("forms.labels.title")}</FormLabel>
                    <FormControl>
                      <Input maxLength={150} {...field} />
                    </FormControl>
                    <FormMessage />
                  </FormItem>
                )}
              />
              <FormField
                control={form.control}
                name="message"
                render={({ field }) => (
                  <FormItem>
                    <FormLabel>{t("status_pages.incidents.message")}</FormLabel>
                    <FormControl>
                      <Textarea className="max-h-72" rows={5} maxLength={5000} {...field} />
                    </FormControl>
                    <FormMessage />
                  </FormItem>
                )}
              />
              <FormField
                control={form.control}
                name="severity"
                render={({ field }) => (
                  <FormItem>
                    <FormLabel>{t("status_pages.incidents.severity")}</FormLabel>
                    <Select value={field.value} onValueChange={field.onChange} disabled={isPending}>
                      <FormControl>
                        <SelectTrigger>
                          <SelectValue />
                        </SelectTrigger>
                      </FormControl>
                      <SelectContent>
                        {SEVERITIES.map((severity) => (
                          <SelectItem key={severity} value={severity}>
                            {t(`status_pages.incidents.severity_${severity}`)}
                          </SelectItem>
                        ))}
                      </SelectContent>
                    </Select>
                    <FormMessage />
                  </FormItem>
                )}
              />
            </fieldset>
            <DialogFooter>
              <Button type="button" variant="outline" onClick={onClose}>
                {t("common.cancel")}
              </Button>
              <Button type="submit" disabled={isPending}>
                {isPending ? t("common.saving") : action}
              </Button>
            </DialogFooter>
          </form>
        </Form>
      </DialogContent>
    </Dialog>
  );
};

export default IncidentDialog;
