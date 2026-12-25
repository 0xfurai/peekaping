import { zodResolver } from "@hookform/resolvers/zod";
import { Loader2 } from "lucide-react";
import { useForm } from "react-hook-form";
import { z } from "zod";
import { Button } from "@/components/ui/button";
import { Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle } from "@/components/ui/dialog";
import { Form, FormControl, FormField, FormItem, FormLabel, FormMessage } from "@/components/ui/form";
import { Input } from "@/components/ui/input";
import { useLocalizedTranslation } from "@/hooks/useTranslation";
import { useReturnFocus } from "@/hooks/useReturnFocus";

const NAME_MAX = 150;

const schema = z.object({ name: z.string().trim().min(1, "common.required").max(NAME_MAX) });

interface GroupNameDialogProps {
  title: string;
  // The group the new one goes into, or the one being renamed
  description?: string;
  submitLabel: string;
  initialName?: string;
  pending: boolean;
  onSubmit: (name: string) => void;
  onClose: () => void;
}

// Asks for a group's name. Mounted only while open, so each opening starts from initialName.
const GroupNameDialog = ({
  title,
  description,
  submitLabel,
  initialName = "",
  pending,
  onSubmit,
  onClose,
}: GroupNameDialogProps) => {
  const { t } = useLocalizedTranslation();
  const returnFocus = useReturnFocus();
  const form = useForm<z.infer<typeof schema>>({
    resolver: zodResolver(schema),
    defaultValues: { name: initialName },
  });

  return (
    <Dialog open onOpenChange={(open) => !open && onClose()}>
      <DialogContent onCloseAutoFocus={returnFocus} {...(description ? {} : { "aria-describedby": undefined })}>
        <DialogHeader>
          <DialogTitle>{title}</DialogTitle>
          {description && <DialogDescription className="break-words">{description}</DialogDescription>}
        </DialogHeader>
        <Form {...form}>
          <form className="space-y-4" onSubmit={form.handleSubmit(({ name }) => onSubmit(name))}>
            <FormField
              control={form.control}
              name="name"
              render={({ field }) => (
                <FormItem>
                  <FormLabel>{t("monitor_groups.name")}</FormLabel>
                  <FormControl>
                    <Input maxLength={NAME_MAX} autoComplete="off" {...field} />
                  </FormControl>
                  <FormMessage />
                </FormItem>
              )}
            />
            <div className="flex justify-end gap-2">
              <Button type="button" variant="outline" onClick={onClose}>
                {t("common.cancel")}
              </Button>
              <Button type="submit" disabled={pending}>
                {pending && <Loader2 className="animate-spin" />}
                {submitLabel}
              </Button>
            </div>
          </form>
        </Form>
      </DialogContent>
    </Dialog>
  );
};

export default GroupNameDialog;
