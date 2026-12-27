import { FormControl, FormDescription, FormField, FormItem, FormLabel } from "@/components/ui/form";
import { Switch } from "@/components/ui/switch";
import { useLocalizedTranslation } from "@/hooks/useTranslation";
import { useFormContext } from "react-hook-form";

const UpsideDown = () => {
  const { t } = useLocalizedTranslation();
  const form = useFormContext();
  const statuses = { up: t("common.up"), down: t("common.down") };

  return (
    <FormField
      control={form.control}
      name="upside_down"
      render={({ field }) => (
        <FormItem className="flex flex-row items-center justify-between gap-4 rounded-lg border p-3 shadow-sm">
          <div className="space-y-0.5">
            <FormLabel>{t("monitors.form.shared.upside_down.label")}</FormLabel>
            <FormDescription>
              {form.watch("type") === "push"
                ? t("monitors.form.shared.upside_down.push_description", statuses)
                : t("monitors.form.shared.upside_down.description", statuses)}
            </FormDescription>
          </div>
          <FormControl>
            <Switch checked={field.value ?? false} onCheckedChange={field.onChange} />
          </FormControl>
        </FormItem>
      )}
    />
  );
};

export default UpsideDown;
