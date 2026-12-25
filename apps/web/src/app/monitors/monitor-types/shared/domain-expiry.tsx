import { Checkbox } from "@/components/ui/checkbox";
import { FormControl, FormDescription, FormField, FormItem, FormLabel } from "@/components/ui/form";
import { useFormContext } from "react-hook-form";
import { useLocalizedTranslation } from "@/hooks/useTranslation";
import { watchesDomain } from "./domain-expiry-support";

// The switch for the domain expiry notifications, for the monitor types that have them
const DomainExpiry = () => {
  const { t } = useLocalizedTranslation();
  const form = useFormContext();
  if (!watchesDomain(form.watch("type"))) return null;

  return (
    <FormField
      control={form.control}
      name="domain_expiry_notification"
      render={({ field }) => (
        <FormItem className="mt-2 flex flex-row items-start space-x-3 space-y-0">
          <FormControl>
            <Checkbox checked={field.value} onCheckedChange={field.onChange} />
          </FormControl>
          <div className="space-y-1 leading-none">
            <FormLabel>{t("monitors.form.shared.domain_expiry.label")}</FormLabel>
            <FormDescription>{t("monitors.form.shared.domain_expiry.description")}</FormDescription>
          </div>
        </FormItem>
      )}
    />
  );
};

export default DomainExpiry;
